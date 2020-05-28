// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1.1/local_aggregation.h"

#include <memory>

#include "src/lib/util/clock.h"
#include "src/lib/util/datetime_util.h"
#include "src/local_aggregation_1.1/aggregation_procedures/aggregation_procedure.h"
#include "src/logger/project_context_factory.h"
#include "src/pb/observation_batch.pb.h"
#include "src/system_data/system_data.h"

namespace cobalt::local_aggregation {

LocalAggregation::LocalAggregation(
    const CobaltConfig &cfg, const logger::ProjectContextFactory *global_project_context_factory,
    const system_data::SystemDataInterface *system_data, util::FileSystem *fs,
    const logger::Encoder *encoder, const logger::ObservationWriter *observation_writer)
    : aggregate_storage_(cfg.local_aggregate_store_dir, fs, global_project_context_factory),
      observation_generator_(&aggregate_storage_, encoder, global_project_context_factory,
                             system_data, observation_writer) {}

util::Status LocalAggregation::AddEvent(const logger::EventRecord &event_record) {
  auto aggregate = aggregate_storage_.GetMetricAggregate(
      event_record.project_context()->project().customer_id(),
      event_record.project_context()->project().project_id(), event_record.metric()->id());

  if (!aggregate) {
    return util::Status(util::StatusCode::NOT_FOUND, "Unable to get MetricAggregate");
  }

  if (!system_clock_) {
    return util::Status(util::StatusCode::UNAVAILABLE, "No system clock. Cannot store event");
  }

  auto current_time_t = std::chrono::system_clock::to_time_t(system_clock_->now());

  AggregationProcedure::TimeInfo time_info;
  time_info.day_index =
      util::TimeToDayIndex(current_time_t, event_record.metric()->time_zone_policy());
  time_info.hour_index =
      util::TimeToHourIndex(current_time_t, event_record.metric()->time_zone_policy());

  for (auto &report : event_record.metric()->reports()) {
    auto procedure = AggregationProcedure::Get(*event_record.metric(), report);
    if (procedure) {
      procedure->UpdateAggregate(time_info, event_record,
                                 &aggregate->mutable_by_report_id()->at(report.id()));
    }
  }

  return aggregate_storage_.SaveMetricAggregate(
      event_record.project_context()->project().customer_id(),
      event_record.project_context()->project().project_id(), event_record.metric()->id());
}

void LocalAggregation::Start(std::unique_ptr<util::SystemClockInterface> clock) {
  system_clock_ = std::move(clock);
  observation_generator_.Start(system_clock_.get());
}

}  // namespace cobalt::local_aggregation
