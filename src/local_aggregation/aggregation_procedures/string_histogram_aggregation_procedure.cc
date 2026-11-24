// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation/aggregation_procedures/string_histogram_aggregation_procedure.h"

#include <optional>
#include <tuple>

#include "src/local_aggregation/aggregation_procedures/aggregation_procedure.h"
#include "src/logger/encoder.h"
#include "src/pb/observation.pb.h"

namespace cobalt::local_aggregation {

bool StringHistogramAggregationProcedure::CanUpdateAggregateData(
    const logger::EventRecord &event_record, const AggregationPeriodBucket &bucket) const {
  return CanBufferString(event_record.event()->string_event().string_value(), bucket,
                         string_buffer_max_);
}

bool StringHistogramAggregationProcedure::HasAggregateData(
    const AggregateData &aggregate_data) const {
  return !aggregate_data.string_histogram().histogram().empty();
}

void StringHistogramAggregationProcedure::UpdateAggregateData(
    const logger::EventRecord &event_record, AggregateData &aggregate_data,
    AggregationPeriodBucket &bucket) {
  if (const std::optional<uint32_t> index = BufferString(
          event_record.event()->string_event().string_value(), bucket, string_buffer_max_);
      index.has_value()) {
    (*aggregate_data.mutable_string_histogram()->mutable_histogram())[*index] += 1;
  }
}

void StringHistogramAggregationProcedure::MergeAggregateData(AggregateData &merged_aggregate_data,
                                                             const AggregateData &aggregate_data) {
  // Merge in the aggregate data's mapping of indexes to their count.
  // This only works correctly if the AggregateData objects are both part of the same
  // AggregationPeriodBucket, such that their string_index values both refer to the same repeated
  // string_hashes field in the bucket.
  for (const auto &[string_index, count] : aggregate_data.string_histogram().histogram()) {
    (*merged_aggregate_data.mutable_string_histogram()->mutable_histogram())[string_index] += count;
  }
}

lib::statusor::StatusOr<std::unique_ptr<Observation>>
StringHistogramAggregationProcedure::GenerateHourlyObservation(
    const AggregateDataToGenerate &bucket) {
  std::vector<std::tuple<std::vector<uint32_t>, std::vector<std::tuple<uint32_t, int64_t>>>> data;
  data.reserve(bucket.aggregate_data.size());

  for (const EventCodesAggregateData &aggregate_data : bucket.aggregate_data) {
    if (!HasAggregateData(aggregate_data.data())) {
      continue;
    }
    const StringHistogram &histogram = aggregate_data.data().string_histogram();
    std::vector<uint32_t> event_codes(aggregate_data.event_codes().begin(),
                                      aggregate_data.event_codes().end());
    std::vector<std::tuple<uint32_t, int64_t>> event_code_histogram;
    for (const auto &[index, count] : histogram.histogram()) {
      event_code_histogram.emplace_back(index, count);
    }

    data.emplace_back(event_codes, event_code_histogram);
  }

  if (data.empty()) {
    return {nullptr};
  }

  std::vector<std::string> hashes;
  for (const std::string &hash : bucket.string_hashes) {
    hashes.push_back(hash);
  }

  return logger::encoder::EncodeStringHistogramObservation(hashes, data, bucket.use_legacy_hash);
}

std::string StringHistogramAggregationProcedure::DebugString() const { return "STRING_HISTOGRAM"; }

}  // namespace cobalt::local_aggregation
