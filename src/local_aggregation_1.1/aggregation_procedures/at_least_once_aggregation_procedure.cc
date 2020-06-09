// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1.1/aggregation_procedures/at_least_once_aggregation_procedure.h"

#include "src/lib/statusor/status_macros.h"
#include "src/pb/observation2.pb.h"
#include "src/registry/packed_event_codes.h"

namespace cobalt::local_aggregation {

AtLeastOnceAggregationProcedure::AtLeastOnceAggregationProcedure(const ReportDefinition &report) {
  // TODO(fxbug.dev/53691): Switch when local_aggregation_period has been switched to
  // OnDeviceAggregationWindow.
  window_.set_days(static_cast<AggregationDays>(report.local_aggregation_period()));
}

void AtLeastOnceAggregationProcedure::UpdateAggregate(const logger::EventRecord &event_record,
                                                      ReportAggregate *aggregate) {
  // TODO(fxbug.dev/53775): Handle the case where event_record is malformed.
  (*(*aggregate->mutable_daily()->mutable_by_day_index())[event_record.event()->day_index()]
        .mutable_by_event_code())[config::PackEventCodes(
                                      event_record.event()->occurrence_event().event_code())]
      .set_at_least_once(true);
}

std::string AtLeastOnceAggregationProcedure::DebugString() const { return "AT_LEAST_ONCE"; }

lib::statusor::StatusOr<AggregationProcedure::GeneratedObservations>
AtLeastOnceAggregationProcedure::GenerateObservations(const TimeInfo &time_info,
                                                      const logger::Encoder *encoder,
                                                      ReportAggregate *aggregate) {
  AggregationProcedure::GeneratedObservations generated;
  uint32_t end_day_index = time_info.day_index;
  uint32_t start_day_index = end_day_index - static_cast<uint32_t>(window_.days()) + 1;
  std::set<uint32_t> occurred_packed_event_vectors;
  for (uint32_t i = end_day_index; i >= start_day_index; --i) {
    auto day_map = aggregate->daily().by_day_index().find(i);
    if (day_map == aggregate->daily().by_day_index().end()) {
      continue;
    }

    for (const auto &[packed_event_vector, aggregate] : day_map->second.by_event_code()) {
      if (aggregate.at_least_once()) {
        occurred_packed_event_vectors.insert(packed_event_vector);
      }
    }
  }

  // TODO(fxbug.dev/53777): Review how to handle this case when adding differential privacy.
  if (occurred_packed_event_vectors.empty()) {
    return generated;
  }

  std::vector<std::tuple<std::vector<uint32_t>, int64_t>> data;

  for (auto &packed_event_vector : occurred_packed_event_vectors) {
    auto event_vector = config::UnpackEventCodes(packed_event_vector);
    data.emplace_back(std::make_tuple(event_vector, 1));
  }

  CB_ASSIGN_OR_RETURN(auto observation, encoder->EncodeIntegerObservation(data));
  generated[end_day_index].push_back(std::move(observation));

  // Cleanup local aggregate store.
  aggregate->mutable_daily()->mutable_by_day_index()->erase(start_day_index);

  return generated;
}

}  // namespace cobalt::local_aggregation
