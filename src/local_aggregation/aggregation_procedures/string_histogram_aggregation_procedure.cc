// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation/aggregation_procedures/string_histogram_aggregation_procedure.h"

#include <tuple>

#include "src/lib/util/datetime_util.h"
#include "src/lib/util/hash.h"
#include "src/local_aggregation/aggregation_procedures/aggregation_procedure.h"
#include "src/logger/encoder.h"
#include "src/pb/observation.pb.h"
#include "src/public/lib/statusor/status_macros.h"

namespace cobalt::local_aggregation {

void StringHistogramAggregationProcedure::UpdateAggregateData(
    const logger::EventRecord &event_record, AggregateData &aggregate_data,
    AggregationPeriodBucket &bucket) {
  StringHistogram *histogram = aggregate_data.mutable_string_histogram();

  std::string bytes =
      util::FarmhashFingerprint(event_record.event()->string_event().string_value());

  for (int i = 0; i < bucket.string_hashes_size(); i++) {
    if (bucket.string_hashes(i) == bytes) {
      (*histogram->mutable_histogram())[i] += 1;
      return;
    }
  }

  if (bucket.string_hashes_size() < string_buffer_max_) {
    // Add new entry
    (*histogram->mutable_histogram())[bucket.string_hashes_size()] += 1;
    bucket.add_string_hashes(bytes);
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

  // TODO(https://fxbug.dev/321745113): Support Farmhash Fingerprint 64 string hashes once they are
  // supported in local aggregation.
  return logger::encoder::EncodeStringHistogramObservation(hashes, data, /*use_legacy_hash=*/true);
}

std::string StringHistogramAggregationProcedure::DebugString() const { return "STRING_HISTOGRAM"; }

}  // namespace cobalt::local_aggregation
