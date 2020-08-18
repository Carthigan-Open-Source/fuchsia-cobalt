// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1.1/aggregation_procedures/string_histogram_aggregation_procedure.h"

#include <tuple>

#include "src/lib/statusor/status_macros.h"
#include "src/lib/util/datetime_util.h"
#include "src/lib/util/hash.h"
#include "src/local_aggregation_1.1/aggregation_procedures/aggregation_procedure.h"
#include "src/pb/observation.pb.h"
#include "src/registry/packed_event_codes.h"

namespace cobalt::local_aggregation {

void StringHistogramAggregationProcedure::UpdateEventCodeAggregate(
    const logger::EventRecord &event_record, EventCodeAggregate *aggregate) {
  StringHistogram *histogram =
      (*aggregate->mutable_by_event_code())[config::PackEventCodes(
                                                event_record.event()->string_event().event_code())]
          .mutable_string_histogram();

  std::string bytes =
      util::FarmhashFingerprint(event_record.event()->string_event().string_value());

  for (int i = 0; i < aggregate->string_hashes_size(); i++) {
    if (aggregate->string_hashes(i) == bytes) {
      (*histogram->mutable_histogram())[i] += 1;
      return;
    }
  }

  if (aggregate->string_hashes_size() < string_buffer_max_) {
    // Add new entry
    (*histogram->mutable_histogram())[aggregate->string_hashes_size()] += 1;
    aggregate->add_string_hashes(bytes);
  }
}

lib::statusor::StatusOr<std::unique_ptr<Observation>>
StringHistogramAggregationProcedure::GenerateHourlyObservation(const logger::Encoder *encoder,
                                                               EventCodeAggregate *aggregate) {
  std::vector<std::tuple<std::vector<uint32_t>, std::vector<std::tuple<uint32_t, int64_t>>>> data;
  data.reserve(aggregate->by_event_code_size());

  for (const auto &[packed_event_codes, metric_aggregate] : aggregate->by_event_code()) {
    const StringHistogram &histogram = metric_aggregate.string_histogram();
    std::vector<uint32_t> event_codes = config::UnpackEventCodes(packed_event_codes);
    std::vector<std::tuple<uint32_t, int64_t>> event_code_histogram;
    for (const auto &[index, count] : histogram.histogram()) {
      event_code_histogram.emplace_back(index, count);
    }

    data.emplace_back(event_codes, event_code_histogram);
  }

  std::vector<std::string> hashes;
  for (const auto &hash : aggregate->string_hashes()) {
    hashes.push_back(hash);
  }

  return encoder->EncodeStringHistogramObservation(hashes, data);
}

std::string StringHistogramAggregationProcedure::DebugString() const { return "STRING_HISTOGRAM"; }

}  // namespace cobalt::local_aggregation
