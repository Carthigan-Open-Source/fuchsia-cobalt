// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/logger/privacy_encoder.h"

#include "src/algorithms/privacy/count_min.h"
#include "src/algorithms/privacy/numeric_encoding.h"
#include "src/algorithms/privacy/poisson.h"
#include "src/algorithms/random/random.h"
#include "src/lib/client/cpp/buckets_config.h"
#include "src/lib/privacy/private_index_decoding.h"
#include "src/logger/event_vector_index.h"
#include "src/pb/observation.pb.h"
#include "src/public/lib/statusor/status_macros.h"

using google::protobuf::RepeatedPtrField;

namespace cobalt::logger {

PrivacyEncoder::PrivacyEncoder(std::unique_ptr<SecureBitGeneratorInterface<uint32_t>> secure_gen,
                               std::unique_ptr<BitGeneratorInterface<uint32_t>> gen)
    : secure_gen_(std::move(secure_gen)), gen_(std::move(gen)) {}

std::unique_ptr<PrivacyEncoder> PrivacyEncoder::MakeSecurePrivacyEncoder() {
  return std::make_unique<PrivacyEncoder>(std::make_unique<SecureRandomNumberGenerator>(),
                                          std::make_unique<RandomNumberGenerator>());
}

lib::statusor::StatusOr<std::vector<std::unique_ptr<Observation>>>
PrivacyEncoder::MaybeMakePrivateObservations(std::unique_ptr<Observation> observation,
                                             const MetricDefinition &metric_def,
                                             const ReportDefinition &report_def) {
  switch (report_def.privacy_mechanism()) {
    case ReportDefinition::DE_IDENTIFICATION: {
      std::vector<std::unique_ptr<Observation>> observations;
      observations.push_back(std::move(observation));
      return observations;
    }
    case ReportDefinition::SHUFFLED_DIFFERENTIAL_PRIVACY:
      return MakePrivateObservations(observation.get(), metric_def, report_def);
    case ReportDefinition::PRIVACY_MECHANISM_UNSPECIFIED:
      return Status(StatusCode::INVALID_ARGUMENT, "report has unspecified privacy mechanism.");
    default:
      return Status(StatusCode::INVALID_ARGUMENT, "report has unrecognized privacy mechanism.");
  }
}

lib::statusor::StatusOr<std::vector<std::unique_ptr<Observation>>>
PrivacyEncoder::MakePrivateObservations(const Observation *observation,
                                        const MetricDefinition &metric_def,
                                        const ReportDefinition &report_def) {
  // Check that the report is using shuffled differential privacy and return if not.
  if (report_def.privacy_mechanism() != ReportDefinition::SHUFFLED_DIFFERENTIAL_PRIVACY) {
    return Status(StatusCode::INVALID_ARGUMENT, "report has no added privacy.");
  }
  // If |observation| is null, then proceed with an empty list of indices.
  std::vector<uint64_t> indices;
  if (observation) {
    CB_ASSIGN_OR_RETURN(indices, PrepareIndexVector(*observation, metric_def, report_def));
  }
  CB_ASSIGN_OR_RETURN(std::vector<uint64_t> indices_with_noise,
                      AddNoise(indices, metric_def, report_def));
  CB_ASSIGN_OR_RETURN(std::vector<uint64_t> filtered_indices_with_noise,
                      FilterIndices(indices_with_noise, metric_def, report_def));

  return ObservationsFromIndices(filtered_indices_with_noise);
}

lib::statusor::StatusOr<std::vector<uint64_t>> PrivacyEncoder::FilterIndices(
    const std::vector<uint64_t> &indices, const MetricDefinition &metric_def,
    const ReportDefinition &report_def) {
  switch (report_def.report_type()) {
    // These reports do not have any impossible indices.
    case ReportDefinition::UNIQUE_DEVICE_COUNTS:
    case ReportDefinition::FLEETWIDE_OCCURRENCE_COUNTS:
    case ReportDefinition::HOURLY_VALUE_NUMERIC_STATS:
    case ReportDefinition::UNIQUE_DEVICE_NUMERIC_STATS:
    case ReportDefinition::FLEETWIDE_MEANS:
    case ReportDefinition::STRING_COUNTS:
    case ReportDefinition::UNIQUE_DEVICE_STRING_COUNTS: {
      return indices;
    }
    case ReportDefinition::HOURLY_VALUE_HISTOGRAMS:
    case ReportDefinition::UNIQUE_DEVICE_HISTOGRAMS: {
      return FilterImpossibleUniqueDeviceHistogramsBuckets(indices, metric_def, report_def);
    }
    case ReportDefinition::FLEETWIDE_HISTOGRAMS: {
      return FilterImpossibleFleetwideHistogramsBuckets(indices, metric_def, report_def);
    }
    default:
      return Status(StatusCode::UNIMPLEMENTED, "this is not yet implemented");
  }
}

lib::statusor::StatusOr<std::vector<uint64_t>>
PrivacyEncoder::FilterImpossibleUniqueDeviceHistogramsBuckets(const std::vector<uint64_t> &indices,
                                                              const MetricDefinition &metric_def,
                                                              const ReportDefinition &report_def) {
  std::unique_ptr<config::IntegerBucketConfig> int_bucket_config =
      config::IntegerBucketConfig::CreateFromProto(report_def.int_buckets());
  std::vector<uint64_t> filtered_indices;
  for (uint64_t index : indices) {
    std::vector<uint32_t> event_vector;
    uint32_t bucket_index;
    CB_RETURN_IF_ERROR(DecodePrivateIndexAsHistogramBucketIndex(
        index, metric_def.metric_dimensions(), int_bucket_config->OverflowBucket(), &event_vector,
        &bucket_index));
    if (!int_bucket_config->IsImpossibleBucket(bucket_index)) {
      filtered_indices.push_back(index);
    }
  }
  return filtered_indices;
}

lib::statusor::StatusOr<std::vector<uint64_t>>
PrivacyEncoder::FilterImpossibleFleetwideHistogramsBuckets(const std::vector<uint64_t> &indices,
                                                           const MetricDefinition &metric_def,
                                                           const ReportDefinition &report_def) {
  std::unique_ptr<config::IntegerBucketConfig> int_bucket_config;
  switch (metric_def.metric_type()) {
    case MetricDefinition::INTEGER: {
      int_bucket_config = config::IntegerBucketConfig::CreateFromProto(report_def.int_buckets());
      break;
    }
    case MetricDefinition::INTEGER_HISTOGRAM: {
      int_bucket_config = config::IntegerBucketConfig::CreateFromProto(metric_def.int_buckets());
      break;
    }
    default:
      return Status(StatusCode::INVALID_ARGUMENT,
                    "invalid metric type with FLEETWIDE_HISTOGRAMS report.");
  }
  std::vector<uint64_t> filtered_indices;
  for (uint64_t index : indices) {
    std::vector<uint32_t> event_vector;
    uint32_t bucket_index;
    double bucket_count;
    CB_RETURN_IF_ERROR(DecodePrivateIndexAsHistogramBucketIndexAndCount(
        index, metric_def.metric_dimensions(), int_bucket_config->OverflowBucket(),
        report_def.max_count(), report_def.num_index_points(), &event_vector, &bucket_index,
        &bucket_count));
    if (!int_bucket_config->IsImpossibleBucket(bucket_index)) {
      filtered_indices.push_back(index);
    }
  }
  return filtered_indices;
}

lib::statusor::StatusOr<uint64_t> PrivacyEncoder::MaxIndexForReport(
    const MetricDefinition &metric_def, const ReportDefinition &report_def) {
  CB_ASSIGN_OR_RETURN(const uint64_t num_event_vectors,
                      GetNumEventVectors(metric_def.metric_dimensions()));
  switch (report_def.report_type()) {
    case ReportDefinition::UNIQUE_DEVICE_COUNTS: {
      return num_event_vectors - 1;
    }
    case ReportDefinition::FLEETWIDE_OCCURRENCE_COUNTS:
    case ReportDefinition::HOURLY_VALUE_NUMERIC_STATS:
    case ReportDefinition::UNIQUE_DEVICE_NUMERIC_STATS: {
      return (num_event_vectors * report_def.num_index_points()) - 1;
    }
    case ReportDefinition::FLEETWIDE_MEANS: {
      return (2 * (num_event_vectors * report_def.num_index_points())) - 1;
    }
    case ReportDefinition::HOURLY_VALUE_HISTOGRAMS:
    case ReportDefinition::UNIQUE_DEVICE_HISTOGRAMS: {
      lib::statusor::StatusOr<uint32_t> num_buckets =
          GetNumHistogramBuckets(report_def.int_buckets());
      if (!num_buckets.ok()) {
        return num_buckets;
      }
      return (num_event_vectors * num_buckets.value()) - 1;
    }
    case ReportDefinition::FLEETWIDE_HISTOGRAMS: {
      lib::statusor::StatusOr<uint32_t> num_buckets =
          GetNumHistogramBuckets(report_def.int_buckets());
      switch (metric_def.metric_type()) {
        case MetricDefinition::INTEGER: {
          num_buckets = GetNumHistogramBuckets(report_def.int_buckets());
          break;
        }
        case MetricDefinition::INTEGER_HISTOGRAM: {
          num_buckets = GetNumHistogramBuckets(metric_def.int_buckets());
          break;
        }
        default:
          return Status(StatusCode::INVALID_ARGUMENT,
                        "invalid metric type with FLEETWIDE_HISTOGRAMS report.");
      }
      return (num_event_vectors * num_buckets.value() * report_def.num_index_points()) - 1;
    }
    case ReportDefinition::STRING_COUNTS: {
      CB_ASSIGN_OR_RETURN(size_t num_cells_per_hash, GetNumCountMinCellsPerHash(report_def));
      CB_ASSIGN_OR_RETURN(size_t num_hashes, GetNumCountMinHashes(report_def));
      return (num_cells_per_hash * num_hashes * num_event_vectors * report_def.num_index_points()) -
             1;
    }
    case ReportDefinition::UNIQUE_DEVICE_STRING_COUNTS: {
      CB_ASSIGN_OR_RETURN(size_t num_cells_per_hash, GetNumCountMinCellsPerHash(report_def));
      CB_ASSIGN_OR_RETURN(size_t num_hashes, GetNumCountMinHashes(report_def));
      return (num_cells_per_hash * num_hashes * num_event_vectors) - 1;
    }
    default:
      return Status(StatusCode::UNIMPLEMENTED, "this is not yet implemented");
  }
}

lib::statusor::StatusOr<uint32_t> PrivacyEncoder::GetNumHistogramBuckets(
    const IntegerBuckets &int_buckets) {
  uint32_t num_buckets = 2;
  switch (int_buckets.buckets_case()) {
    case IntegerBuckets::kExponential:
      num_buckets += int_buckets.exponential().num_buckets();
      break;
    case IntegerBuckets::kLinear:
      num_buckets += int_buckets.linear().num_buckets();
      break;
    default:
      return Status(StatusCode::INVALID_ARGUMENT, "invalid IntegerBuckets type");
  }
  return num_buckets;
}

lib::statusor::StatusOr<size_t> PrivacyEncoder::GetNumCountMinCellsPerHash(
    const ReportDefinition &report_def) {
  switch (report_def.report_type()) {
    case ReportDefinition::STRING_COUNTS:
    case ReportDefinition::UNIQUE_DEVICE_STRING_COUNTS: {
      return report_def.string_sketch_params().num_cells_per_hash();
    }
    default: {
      return Status(StatusCode::INVALID_ARGUMENT,
                    "report must have type StringCounts or UniqueDeviceStringCounts");
    }
  }
}

lib::statusor::StatusOr<size_t> PrivacyEncoder::GetNumCountMinHashes(
    const ReportDefinition &report_def) {
  switch (report_def.report_type()) {
    case ReportDefinition::STRING_COUNTS:
    case ReportDefinition::UNIQUE_DEVICE_STRING_COUNTS: {
      return report_def.string_sketch_params().num_hashes();
    }
    default: {
      return Status(StatusCode::INVALID_ARGUMENT,
                    "report must have type StringCounts or UniqueDeviceStringCounts");
    }
  }
}

lib::statusor::StatusOr<std::vector<uint64_t>> PrivacyEncoder::PrepareIndexVector(
    const Observation &observation, const MetricDefinition &metric_def,
    const ReportDefinition &report_def) {
  std::vector<uint64_t> indices;
  switch (report_def.report_type()) {
    case ReportDefinition::UNIQUE_DEVICE_COUNTS: {
      CB_ASSIGN_OR_RETURN(indices, PrepareIndexVectorForUniqueDeviceCount(observation, metric_def));
      break;
    }
    case ReportDefinition::FLEETWIDE_OCCURRENCE_COUNTS:
    case ReportDefinition::HOURLY_VALUE_NUMERIC_STATS:
    case ReportDefinition::UNIQUE_DEVICE_NUMERIC_STATS: {
      CB_ASSIGN_OR_RETURN(indices, PrepareIndexVectorForPerDeviceIntegerReport(
                                       observation, metric_def, report_def));
      break;
    }
    case ReportDefinition::FLEETWIDE_MEANS: {
      CB_ASSIGN_OR_RETURN(
          indices, PrepareIndexVectorForFleetwideMeansReport(observation, metric_def, report_def));
      break;
    }
    case ReportDefinition::HOURLY_VALUE_HISTOGRAMS:
    case ReportDefinition::UNIQUE_DEVICE_HISTOGRAMS: {
      CB_ASSIGN_OR_RETURN(indices, PrepareIndexVectorForPerDeviceHistogramsReport(
                                       observation, metric_def, report_def));
      break;
    }
    case ReportDefinition::FLEETWIDE_HISTOGRAMS: {
      CB_ASSIGN_OR_RETURN(indices, PrepareIndexVectorForFleetwideHistogramsReport(
                                       observation, metric_def, report_def));
      break;
    }
    case ReportDefinition::STRING_COUNTS: {
      CB_ASSIGN_OR_RETURN(size_t num_cells_per_hash, GetNumCountMinCellsPerHash(report_def));
      CB_ASSIGN_OR_RETURN(size_t num_hashes, GetNumCountMinHashes(report_def));
      CB_ASSIGN_OR_RETURN(
          indices, PrepareIndexVectorForStringCountsReport(observation, metric_def, report_def,
                                                           num_cells_per_hash, num_hashes));
      break;
    }
    case ReportDefinition::UNIQUE_DEVICE_STRING_COUNTS: {
      CB_ASSIGN_OR_RETURN(size_t num_cells_per_hash, GetNumCountMinCellsPerHash(report_def));
      CB_ASSIGN_OR_RETURN(size_t num_hashes, GetNumCountMinHashes(report_def));
      CB_ASSIGN_OR_RETURN(indices,
                          PrepareIndexVectorForUniqueDeviceStringCountsReport(
                              observation, metric_def, report_def, num_cells_per_hash, num_hashes));
      break;
    }

    default:
      return Status(StatusCode::UNIMPLEMENTED, "this is not yet implemented");
  }
  return indices;
}

std::vector<std::unique_ptr<Observation>> PrivacyEncoder::ObservationsFromIndices(
    const std::vector<uint64_t> &indices) {
  std::vector<std::unique_ptr<Observation>> observations;
  for (uint64_t index : indices) {
    auto observation = std::make_unique<Observation>();
    auto *private_index = observation->mutable_private_index();
    private_index->set_index(index);
    observations.push_back(std::move(observation));
  }
  auto observation = std::make_unique<Observation>();
  observation->mutable_report_participation();
  observations.push_back(std::move(observation));
  return observations;
}

lib::statusor::StatusOr<std::vector<uint64_t>> PrivacyEncoder::AddNoise(
    const std::vector<uint64_t> &indices, const MetricDefinition &metric_def,
    const ReportDefinition &report_def) {
  CB_ASSIGN_OR_RETURN(uint64_t max_index, MaxIndexForReport(metric_def, report_def));

  for (auto index : indices) {
    if (index > max_index) {
      return Status(StatusCode::INVALID_ARGUMENT, "index is outside the range of valid indices.");
    }
  }

  double lambda = report_def.shuffled_dp().poisson_mean();
  if (lambda < 0) {
    return Status(StatusCode::INVALID_ARGUMENT, "poisson_mean is negative.");
  }
  return ApplyPoissonNoise(indices, max_index, PoissonParameter(lambda), secure_gen_.get());
}

lib::statusor::StatusOr<std::vector<uint64_t>>
PrivacyEncoder::PrepareIndexVectorForUniqueDeviceCount(const Observation &observation,
                                                       const MetricDefinition &metric_def) {
  if (!observation.has_integer()) {
    return Status(StatusCode::INVALID_ARGUMENT, "observation type is not IntegerObservation.");
  }
  std::vector<uint64_t> occurred_indices;
  for (const auto &value : observation.integer().values()) {
    if (value.value() == 1) {
      std::vector<uint32_t> event_codes(value.event_codes().begin(), value.event_codes().end());
      CB_ASSIGN_OR_RETURN(auto index, EventVectorToIndex(event_codes, metric_def));
      occurred_indices.push_back(index);
    }
  }
  return occurred_indices;
}

lib::statusor::StatusOr<std::vector<uint64_t>>
PrivacyEncoder::PrepareIndexVectorForPerDeviceIntegerReport(const Observation &observation,
                                                            const MetricDefinition &metric_def,
                                                            const ReportDefinition &report_def) {
  if (!observation.has_integer()) {
    return Status(StatusCode::INVALID_ARGUMENT, "observation type is not IntegerObservation.");
  }

  CB_ASSIGN_OR_RETURN(const uint64_t num_event_vectors,
                      GetNumEventVectors(metric_def.metric_dimensions()));
  std::vector<uint64_t> occurred_indices;
  for (const auto &value : observation.integer().values()) {
    std::vector<uint32_t> event_codes(value.event_codes().begin(), value.event_codes().end());
    CB_ASSIGN_OR_RETURN(auto event_vector_index, EventVectorToIndex(event_codes, metric_def));
    int64_t clipped_value = ClipValue(value.value(), report_def);
    uint64_t value_index =
        IntegerToIndex(clipped_value, report_def.min_value(), report_def.max_value(),
                       report_def.num_index_points(), gen_.get());
    occurred_indices.push_back(
        ValueAndEventVectorIndicesToIndex(value_index, event_vector_index, num_event_vectors - 1));
  }

  return occurred_indices;
}

lib::statusor::StatusOr<std::vector<uint64_t>>
PrivacyEncoder::PrepareIndexVectorForFleetwideMeansReport(const Observation &observation,
                                                          const MetricDefinition &metric_def,
                                                          const ReportDefinition &report_def) {
  std::vector<uint64_t> occurred_indices;
  if (!observation.has_sum_and_count()) {
    return Status(StatusCode::INVALID_ARGUMENT, "observation type is not SumAndCountObservation.");
  }

  CB_ASSIGN_OR_RETURN(const uint64_t num_event_vectors,
                      GetNumEventVectors(metric_def.metric_dimensions()));
  for (const auto &value : observation.sum_and_count().sums_and_counts()) {
    std::vector<uint32_t> event_codes(value.event_codes().begin(), value.event_codes().end());
    CB_ASSIGN_OR_RETURN(auto event_vector_index, EventVectorToIndex(event_codes, metric_def));

    int64_t clipped_sum = ClipValue(value.sum(), report_def);
    uint64_t sum_index = IntegerToIndex(clipped_sum, report_def.min_value(), report_def.max_value(),
                                        report_def.num_index_points(), gen_.get());
    uint64_t clipped_count = ClipCount(value.count(), report_def);
    uint64_t count_index = CountToIndex(clipped_count, report_def.max_count(),
                                        report_def.num_index_points(), gen_.get());
    occurred_indices.push_back(
        ValueAndEventVectorIndicesToIndex(sum_index, event_vector_index, num_event_vectors - 1));
    occurred_indices.push_back(
        ValueAndEventVectorIndicesToIndex(count_index, event_vector_index, num_event_vectors - 1));
  }

  return occurred_indices;
}

lib::statusor::StatusOr<std::vector<uint64_t>>
PrivacyEncoder::PrepareIndexVectorForPerDeviceHistogramsReport(const Observation &observation,
                                                               const MetricDefinition &metric_def,
                                                               const ReportDefinition &report_def) {
  std::vector<uint64_t> occurred_indices;
  if (!observation.has_integer()) {
    return Status(StatusCode::INVALID_ARGUMENT, "observation type is not IntegerObservation.");
  }

  CB_ASSIGN_OR_RETURN(const uint64_t num_event_vectors,
                      GetNumEventVectors(metric_def.metric_dimensions()));
  std::unique_ptr<config::IntegerBucketConfig> integer_buckets =
      config::IntegerBucketConfig::CreateFromProto(report_def.int_buckets());

  for (const auto &value : observation.integer().values()) {
    std::vector<uint32_t> event_codes(value.event_codes().begin(), value.event_codes().end());
    CB_ASSIGN_OR_RETURN(auto event_vector_index, EventVectorToIndex(event_codes, metric_def));

    uint32_t bucket_index = integer_buckets->BucketIndex(value.value());
    occurred_indices.push_back(
        ValueAndEventVectorIndicesToIndex(bucket_index, event_vector_index, num_event_vectors - 1));
  }

  return occurred_indices;
}

lib::statusor::StatusOr<std::vector<uint64_t>>
PrivacyEncoder::PrepareIndexVectorForFleetwideHistogramsReport(const Observation &observation,
                                                               const MetricDefinition &metric_def,
                                                               const ReportDefinition &report_def) {
  std::vector<uint64_t> occurred_indices;
  if (!observation.has_index_histogram()) {
    return Status(StatusCode::INVALID_ARGUMENT,
                  "observation type is not IndexHistogramObservation.");
  }

  CB_ASSIGN_OR_RETURN(const uint64_t num_event_vectors,
                      GetNumEventVectors(metric_def.metric_dimensions()));
  for (const auto &histogram : observation.index_histogram().index_histograms()) {
    std::vector<uint32_t> event_codes(histogram.event_codes().begin(),
                                      histogram.event_codes().end());
    CB_ASSIGN_OR_RETURN(auto event_vector_index, EventVectorToIndex(event_codes, metric_def));

    for (int i = 0; i < histogram.bucket_indices_size(); ++i) {
      uint64_t clipped_count = ClipCount(histogram.bucket_counts(i), report_def);
      uint64_t histogram_index = HistogramBucketAndCountToIndex(
          histogram.bucket_indices(i), clipped_count, report_def.max_count(),
          report_def.num_index_points(), gen_.get());
      occurred_indices.push_back(ValueAndEventVectorIndicesToIndex(
          histogram_index, event_vector_index, num_event_vectors - 1));
    }
  }
  return occurred_indices;
}

lib::statusor::StatusOr<std::vector<uint64_t>>
PrivacyEncoder::PrepareIndexVectorForStringCountsReport(const Observation &observation,
                                                        const MetricDefinition &metric_def,
                                                        const ReportDefinition &report_def,
                                                        size_t num_cells_per_hash,
                                                        size_t num_hashes) {
  if (!observation.has_string_histogram()) {
    return Status(StatusCode::INVALID_ARGUMENT,
                  "observation type is not StringHistogramObservation.");
  }
  CB_ASSIGN_OR_RETURN(const uint64_t num_event_vectors,
                      GetNumEventVectors(metric_def.metric_dimensions()));
  std::vector<uint64_t> occurred_indices;

  for (const auto &string_histogram : observation.string_histogram().string_histograms()) {
    std::vector<uint32_t> event_codes(string_histogram.event_codes().begin(),
                                      string_histogram.event_codes().end());
    CB_ASSIGN_OR_RETURN(auto event_vector_index, EventVectorToIndex(event_codes, metric_def));

    // TODO(https://fxbug.dev/322409910): Delete usage of legacy hash after clients no longer store
    // them. Use legacy hashes if they're present. Use Farmhash Fingerprint 64 hashes otherwise.
    const RepeatedPtrField<std::string> &string_hashes =
        observation.string_histogram().string_hashes().empty()
            ? observation.string_histogram().string_hashes_ff64()
            : observation.string_histogram().string_hashes();
    CB_ASSIGN_OR_RETURN(
        CountMin<uint64_t> count_min,
        MakeCountMinSketch(string_histogram, string_hashes, num_cells_per_hash, num_hashes));

    for (size_t cell_index = 0; cell_index < count_min.size(); ++cell_index) {
      CB_ASSIGN_OR_RETURN(uint64_t cell_value, count_min.GetCellValue(cell_index));
      if (cell_value > 0) {
        uint64_t clipped_count = ClipCount(cell_value, report_def);
        uint64_t count_min_index =
            HistogramBucketAndCountToIndex(cell_index, clipped_count, report_def.max_count(),
                                           report_def.num_index_points(), gen_.get());
        occurred_indices.push_back(ValueAndEventVectorIndicesToIndex(
            count_min_index, event_vector_index, num_event_vectors - 1));
      }
    }
  }
  return occurred_indices;
}

lib::statusor::StatusOr<std::vector<uint64_t>>
PrivacyEncoder::PrepareIndexVectorForUniqueDeviceStringCountsReport(
    const Observation &observation, const MetricDefinition &metric_def,
    const ReportDefinition &report_def, size_t num_cells_per_hash, size_t num_hashes) {
  if (!observation.has_string_histogram()) {
    return Status(StatusCode::INVALID_ARGUMENT,
                  "observation type is not StringHistogramObservation.");
  }
  CB_ASSIGN_OR_RETURN(const uint64_t num_event_vectors,
                      GetNumEventVectors(metric_def.metric_dimensions()));
  std::vector<uint64_t> occurred_indices;

  for (const auto &string_histogram : observation.string_histogram().string_histograms()) {
    std::vector<uint32_t> event_codes(string_histogram.event_codes().begin(),
                                      string_histogram.event_codes().end());
    CB_ASSIGN_OR_RETURN(auto event_vector_index, EventVectorToIndex(event_codes, metric_def));

    // TODO(https://fxbug.dev/322409910): Delete usage of legacy hash after clients no longer store
    // them. Use legacy hashes if they're present. Use Farmhash Fingerprint 64 hashes otherwise.
    const RepeatedPtrField<std::string> &string_hashes =
        observation.string_histogram().string_hashes().empty()
            ? observation.string_histogram().string_hashes_ff64()
            : observation.string_histogram().string_hashes();
    CB_ASSIGN_OR_RETURN(
        CountMin<uint64_t> count_min,
        MakeCountMinSketch(string_histogram, string_hashes, num_cells_per_hash, num_hashes));

    for (size_t cell_index = 0; cell_index < count_min.size(); ++cell_index) {
      CB_ASSIGN_OR_RETURN(uint64_t cell_value, count_min.GetCellValue(cell_index));
      if (cell_value > 0) {
        occurred_indices.push_back(ValueAndEventVectorIndicesToIndex(cell_index, event_vector_index,
                                                                     num_event_vectors - 1));
      }
    }
  }
  return occurred_indices;
}

int64_t PrivacyEncoder::ClipValue(int64_t value, const ReportDefinition &report_def) {
  if (value > report_def.max_value()) {
    return report_def.max_value();
  }
  if (value < report_def.min_value()) {
    return report_def.min_value();
  }
  return value;
}

uint64_t PrivacyEncoder::ClipCount(uint64_t count, const ReportDefinition &report_def) {
  if (count > report_def.max_count()) {
    return report_def.max_count();
  }
  return count;
}

lib::statusor::StatusOr<CountMin<uint64_t>> PrivacyEncoder::MakeCountMinSketch(
    const IndexHistogram &string_histogram, const RepeatedPtrField<std::string> &string_hashes,
    size_t num_cells_per_hash, size_t num_hashes) {
  auto count_min = CountMin<uint64_t>::MakeSketch(num_cells_per_hash, num_hashes);
  for (int i = 0; i < string_histogram.bucket_indices_size(); ++i) {
    const std::string &string_hash =
        string_hashes.at(static_cast<int>(string_histogram.bucket_indices(i)));
    count_min.Increment(string_hash, string_histogram.bucket_counts(i));
  }
  return count_min;
}

}  // namespace cobalt::logger
