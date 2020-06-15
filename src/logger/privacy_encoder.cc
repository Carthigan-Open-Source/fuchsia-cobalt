#include "src/logger/privacy_encoder.h"

#include "src/lib/statusor/status_macros.h"
#include "src/logger/event_vector_index.h"

namespace cobalt::logger {

lib::statusor::StatusOr<std::vector<Observation>> PrivacyEncoder::MakePrivateObservations(
    const Observation *observation, const MetricDefinition &metric_def,
    const ReportDefinition &report_def) {
  // Check that the report has a nontrivial privacy level and return if not.
  if (report_def.privacy_level() == ReportDefinition::NO_ADDED_PRIVACY) {
    return util::Status(util::INVALID_ARGUMENT, "report has no added privacy.");
  }
  // If |observation| is null, then proceed with an empty list of indices.
  std::vector<uint64_t> indices;
  if (observation) {
    CB_ASSIGN_OR_RETURN(indices, PrepareIndexVector(*observation, metric_def, report_def));
  }
  std::vector<uint64_t> indices_with_noise = AddNoise(indices, metric_def, report_def);

  return ObservationsFromIndices(indices_with_noise);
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

    default:
      return util::Status(util::UNIMPLEMENTED, "this is not yet implemented");
  }
  return indices;
}

std::vector<Observation> PrivacyEncoder::ObservationsFromIndices(
    const std::vector<uint64_t> &indices) {
  std::vector<Observation> observations;
  for (uint64_t index : indices) {
    Observation observation;
    auto *private_index = observation.mutable_private_index();
    private_index->set_index(index);
    observations.push_back(observation);
  }
  return observations;
}

std::vector<uint64_t> PrivacyEncoder::AddNoise(const std::vector<uint64_t> &indices,
                                               const MetricDefinition & /*metric_def*/,
                                               const ReportDefinition & /*report_def*/) {
  // TODO(fxbug.dev/53862): Implement privacy noise.
  return indices;
}

lib::statusor::StatusOr<std::vector<uint64_t>>
PrivacyEncoder::PrepareIndexVectorForUniqueDeviceCount(const Observation &observation,
                                                       const MetricDefinition &metric_def) {
  if (!observation.has_integer()) {
    return util::Status(util::INVALID_ARGUMENT, "observation type is not IntegerObservation.");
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

}  // namespace cobalt::logger
