// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1.1/aggregation_procedures/at_least_once_aggregation_procedure.h"

#include "src/lib/statusor/status_macros.h"
#include "src/pb/observation.pb.h"
#include "src/registry/packed_event_codes.h"

namespace cobalt::local_aggregation {

AtLeastOnceAggregationProcedure::AtLeastOnceAggregationProcedure(const ReportDefinition &report)
    : AggregationProcedure(report) {}

void AtLeastOnceAggregationProcedure::UpdateAggregate(const logger::EventRecord &event_record,
                                                      ReportAggregate *aggregate) {
  // TODO(fxbug.dev/53775): Handle the case where event_record is malformed.
  (*(*aggregate->mutable_daily()->mutable_by_day_index())[event_record.event()->day_index()]
        .mutable_by_event_code())[config::PackEventCodes(
                                      event_record.event()->occurrence_event().event_code())]
      .set_at_least_once(true);
}

std::string AtLeastOnceAggregationProcedure::DebugString() const { return "AT_LEAST_ONCE"; }

lib::statusor::StatusOr<std::unique_ptr<Observation>>
AtLeastOnceAggregationProcedure::GenerateSingleObservation(
    const logger::Encoder *encoder, const std::vector<EventCodeAggregate *> &aggregates) {
  std::set<uint32_t> occurred_packed_event_vectors;
  for (const auto *aggregate : aggregates) {
    for (const auto &[packed_event_vector, aggregate] : aggregate->by_event_code()) {
      if (aggregate.at_least_once()) {
        occurred_packed_event_vectors.insert(packed_event_vector);
      }
    }
  }

  std::vector<std::tuple<std::vector<uint32_t>, int64_t>> data;

  for (const auto &packed_event_vector : occurred_packed_event_vectors) {
    auto event_vector = config::UnpackEventCodes(packed_event_vector);
    data.emplace_back(std::make_tuple(event_vector, 1));
  }

  return encoder->EncodeIntegerObservation(data);
}

}  // namespace cobalt::local_aggregation
