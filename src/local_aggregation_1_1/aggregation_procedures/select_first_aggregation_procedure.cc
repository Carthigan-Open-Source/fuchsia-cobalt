// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1_1/aggregation_procedures/select_first_aggregation_procedure.h"

#include "src/lib/statusor/status_macros.h"
#include "src/logger/encoder.h"
#include "src/pb/observation.pb.h"

namespace cobalt::local_aggregation {

SelectFirstAggregationProcedure::SelectFirstAggregationProcedure(const MetricDefinition &metric,
                                                                 const ReportDefinition &report)
    : AggregationProcedure(metric, report),
      is_expedited_(
          (report.system_profile_selection() == SystemProfileSelectionPolicy::REPORT_ALL ||
           report.system_profile_selection() == SystemProfileSelectionPolicy::SELECT_FIRST) &&
          report.privacy_level() == ReportDefinition::NO_ADDED_PRIVACY) {
  // Record only the first event vector that is logged for each aggregation period.
  SetEventVectorBufferMax(1);
}

void SelectFirstAggregationProcedure::UpdateAggregateData(
    const logger::EventRecord & /*event_record*/, AggregateData *aggregate_data,
    EventCodeAggregate * /*aggregate*/) {
  aggregate_data->mutable_at_least_once()->set_at_least_once(true);
}

std::string SelectFirstAggregationProcedure::DebugString() const { return "SELECT_FIRST"; }

lib::statusor::StatusOr<std::unique_ptr<Observation>>
SelectFirstAggregationProcedure::GenerateSingleObservation(
    const std::vector<EventCodeAggregate *> &aggregates,
    const std::set<std::vector<uint32_t>> &event_vectors, const util::TimeInfo &time_info) {
  std::set<std::vector<uint32_t>> event_vectors_to_send;
  for (const EventCodeAggregate *aggregate : aggregates) {
    for (const EventCodesAggregateData &aggregate_data : aggregate->by_event_code()) {
      std::vector<uint32_t> event_vector(aggregate_data.event_codes().begin(),
                                         aggregate_data.event_codes().end());
      if (!event_vectors.count(event_vector)) {
        continue;
      }
      if (aggregate_data.data().at_least_once().last_day_index() >= time_info.day_index) {
        continue;
      }

      event_vectors_to_send.emplace(std::move(event_vector));
    }
  }

  std::vector<std::tuple<std::vector<uint32_t>, int64_t>> data;
  data.reserve(event_vectors_to_send.size());

  for (const std::vector<uint32_t> &event_vector : event_vectors_to_send) {
    data.emplace_back(std::make_tuple(event_vector, 1));
  }

  if (data.empty()) {
    return {nullptr};
  }

  return logger::Encoder::EncodeIntegerObservation(data);
}

void SelectFirstAggregationProcedure::ObservationsCommitted(ReportAggregate *aggregate,
                                                            util::TimeInfo info) const {
  std::vector<EventCodeAggregate *> aggregates = GetEventCodeAggregatesToGenerate(info, aggregate);
  const std::set<std::vector<uint32_t>> &event_vectors =
      SelectEventVectorsForObservation(aggregates);
  for (EventCodeAggregate *event_code_aggregate : aggregates) {
    for (EventCodesAggregateData &aggregate_data : *event_code_aggregate->mutable_by_event_code()) {
      std::vector<uint32_t> event_vector(aggregate_data.event_codes().begin(),
                                         aggregate_data.event_codes().end());
      if (!event_vectors.count(event_vector)) {
        continue;
      }
      if (!aggregate_data.data().at_least_once().at_least_once()) {
        continue;
      }
      if (aggregate_data.data().at_least_once().last_day_index() >= info.day_index) {
        continue;
      }
      aggregate_data.mutable_data()->mutable_at_least_once()->set_last_day_index(info.day_index);
    }
  }
  util::TimeInfo clean_up_time_info = info;
  if (is_expedited_) {
    // Only cleanup data from before the current day, which can be reused for expedited metrics.
    clean_up_time_info = util::TimeInfo::FromDayIndex(info.day_index - 1);
  }
  AggregationProcedure::ObservationsCommitted(aggregate, clean_up_time_info);
}

}  // namespace cobalt::local_aggregation
