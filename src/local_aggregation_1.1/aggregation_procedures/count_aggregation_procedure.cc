// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1.1/aggregation_procedures/count_aggregation_procedure.h"

#include <tuple>

#include "src/lib/statusor/status_macros.h"
#include "src/lib/util/datetime_util.h"
#include "src/local_aggregation_1.1/aggregation_procedures/aggregation_procedure.h"
#include "src/pb/observation2.pb.h"
#include "src/registry/packed_event_codes.h"

namespace cobalt::local_aggregation {

void CountAggregationProcedure::UpdateAggregate(const logger::EventRecord &event_record,
                                                ReportAggregate *aggregate) {
  auto &data =
      (*(*aggregate->mutable_hourly()->mutable_by_hour_id())[event_record.event()->hour_id()]
            .mutable_by_event_code())[config::PackEventCodes(
          event_record.event()->occurrence_event().event_code())];

  data.set_count(data.count() + 1);
}

lib::statusor::StatusOr<AggregationProcedure::GeneratedObservations>
CountAggregationProcedure::GenerateObservations(const TimeInfo &time_info,
                                                const logger::Encoder *encoder,
                                                ReportAggregate *aggregate) {
  GeneratedObservations results;
  std::vector<uint32_t> generated_hours;

  for (const auto &hour : aggregate->hourly().by_hour_id()) {
    if (hour.first <= time_info.hour_id) {
      generated_hours.push_back(hour.first);
      std::vector<std::tuple<std::vector<uint32_t>, int64_t>> data;

      data.reserve(hour.second.by_event_code_size());

      for (const auto &event_code : hour.second.by_event_code()) {
        data.emplace_back(
            std::make_tuple(config::UnpackEventCodes(event_code.first), event_code.second.count()));
      }

      CB_ASSIGN_OR_RETURN(auto observation, encoder->EncodeIntegerObservation(data));
      results[util::HourIdToDayIndex(hour.first)].push_back(std::move(observation));
    }
  }

  for (const auto hour : generated_hours) {
    aggregate->mutable_hourly()->mutable_by_hour_id()->erase(hour);
  }

  return results;
}

std::string CountAggregationProcedure::DebugString() const { return "COUNT"; }

}  // namespace cobalt::local_aggregation
