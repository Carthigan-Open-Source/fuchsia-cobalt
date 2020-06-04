// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1.1/observation_generator.h"

#include <thread>

#include "absl/strings/str_cat.h"
#include "src/lib/statusor/status_macros.h"
#include "src/lib/util/clock.h"
#include "src/lib/util/datetime_util.h"
#include "src/local_aggregation_1.1/aggregation_procedures/aggregation_procedure.h"
#include "src/local_aggregation_1.1/local_aggregate_storage.h"
#include "src/logger/observation_writer.h"
#include "src/pb/metadata_builder.h"
#include "src/system_data/system_data.h"

namespace cobalt::local_aggregation {

const std::chrono::seconds kDefaultGenerateObsInterval = std::chrono::hours(1);

ObservationGenerator::ObservationGenerator(
    LocalAggregateStorage* aggregate_storage, const logger::Encoder* encoder,
    const logger::ProjectContextFactory* global_project_context_factory,
    const system_data::SystemDataInterface* system_data,
    const logger::ObservationWriter* observation_writer)
    : aggregate_storage_(aggregate_storage),
      encoder_(encoder),
      global_project_context_factory_(global_project_context_factory),
      metadata_builder_(system_data),
      observation_writer_(observation_writer),
      steady_clock_(new util::SteadyClock()),
      generate_obs_interval_(kDefaultGenerateObsInterval) {}

void ObservationGenerator::Start(util::SystemClockInterface* clock) {
  auto locked = protected_fields_.lock();
  locked->shut_down = false;
  worker_thread_ = std::thread([this, clock]() mutable { this->Run(clock); });
}

void ObservationGenerator::ShutDown() {
  if (worker_thread_.joinable()) {
    {
      auto locked = protected_fields_.lock();
      locked->shut_down = true;
      locked->wakeup_notifier.notify_all();
    }
    worker_thread_.join();
  } else {
    protected_fields_.lock()->shut_down = true;
  }
}

void ObservationGenerator::Run(util::SystemClockInterface* clock) {
  auto start_time = steady_clock_->now();
  // Schedule Observation generation to happen now.
  next_generate_obs_ = start_time;
  auto locked = protected_fields_.lock();
  while (true) {
    // Exit if a shutdown has been requested.
    if (locked->shut_down) {
      return;
    }

    // Sleep until the next scheduled observation generation or until notified of a shutdown.
    locked->wakeup_notifier.wait_until(locked, next_generate_obs_,
                                       [&locked]() { return locked->shut_down; });

    GenerateObservations(clock->now(), steady_clock_->now());
  }
}

util::Status ObservationGenerator::GenerateObservations(
    std::chrono::system_clock::time_point system_time,
    std::chrono::steady_clock::time_point steady_time) {
  auto current_time_t = std::chrono::system_clock::to_time_t(system_time);
  AggregationProcedure::TimeInfo time_info;
  auto final_day_index_utc = util::TimeToDayIndex(current_time_t, MetricDefinition::UTC) - 1;
  auto final_day_index_local = util::TimeToDayIndex(current_time_t, MetricDefinition::LOCAL) - 1;

  auto current_epoch = util::ToUnixSeconds(system_time);
  current_epoch -= util::kNumUnixSecondsPerHour;
  auto last_hour_time_t =
      std::chrono::system_clock::to_time_t(util::FromUnixSeconds(current_epoch));
  auto final_hour_id_utc = util::TimeToHourId(last_hour_time_t, MetricDefinition::UTC);
  auto final_hour_id_local = util::TimeToHourId(last_hour_time_t, MetricDefinition::LOCAL);

  if (steady_time >= next_generate_obs_) {
    next_generate_obs_ += generate_obs_interval_;
    for (auto& project_id : global_project_context_factory_->ListProjects()) {
      auto project = global_project_context_factory_->NewProjectContext(std::get<0>(project_id),
                                                                        std::get<1>(project_id));

      for (auto& metric_id : project->ListMetrics()) {
        const auto* metric = project->GetMetric(metric_id);
        auto* aggregate = aggregate_storage_->GetMetricAggregate(
            project->project().customer_id(), project->project().project_id(), metric->id());
        auto metric_ref = project->RefMetric(metric);

        time_info.day_index = final_day_index_utc;
        time_info.hour_id = final_hour_id_utc;
        if (metric->time_zone_policy() == MetricDefinition::LOCAL) {
          time_info.day_index = final_day_index_local;
          time_info.hour_id = final_hour_id_local;
        }

        for (const auto& report : metric->reports()) {
          auto procedure = AggregationProcedure::Get(*metric, report);

          if (procedure && aggregate->mutable_by_report_id()->count(report.id())) {
            CB_ASSIGN_OR_RETURN(
                auto observations_by_day,
                procedure->GenerateObservations(
                    time_info, encoder_, &aggregate->mutable_by_report_id()->at(report.id())));

            for (const auto& observation_day : observations_by_day) {
              for (const auto& observation : observation_day.second) {
                auto status = observation_writer_->WriteObservation(
                    *observation,
                    metadata_builder_.Build(metric_ref, report, observation_day.first));
                if (status != logger::kOK) {
                  return util::Status(util::StatusCode::INTERNAL,
                                      absl::StrCat("Unable to write observation: ", status));
                }
              }
            }
          }
        }

        aggregate_storage_->SaveMetricAggregate(project->project().customer_id(),
                                                project->project().project_id(), metric->id());
      }
    }
  }

  return util::Status::OK;
}

}  // namespace cobalt::local_aggregation
