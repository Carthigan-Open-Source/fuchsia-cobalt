// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1_1/local_aggregate_storage/local_aggregate_storage.h"

#include <memory>

#include "src/local_aggregation_1_1/local_aggregate_storage/delayed_local_aggregate_storage.h"
#include "src/local_aggregation_1_1/local_aggregate_storage/immediate_local_aggregate_storage.h"
#include "src/logging.h"

namespace cobalt::local_aggregation {

std::unique_ptr<LocalAggregateStorage> LocalAggregateStorage::New(
    StorageStrategy strategy, std::string base_directory, util::FileSystem* fs,
    const logger::ProjectContextFactory* global_project_context_factory) {
  switch (strategy) {
    case StorageStrategy::Immediate:
      return std::make_unique<ImmediateLocalAggregateStorage>(std::move(base_directory), fs,
                                                              global_project_context_factory);

    case StorageStrategy::Delayed:
      return std::make_unique<DelayedLocalAggregateStorage>(std::move(base_directory), fs,
                                                            global_project_context_factory);
  }
}

bool LocalAggregateStorage::MigrateStoredData(MetricAggregate& metric) {
  bool changed = false;

  if (metric.deprecated_by_system_profile_size() > 0) {
    // NOTE(fxbug.dev/87271): This is needed to clean up excess by_system_profiles in the aggregate
    // store. Do not delete unless you are *certain* there are no devices in the wild that still
    // need this cleanup
    metric.clear_deprecated_by_system_profile();
    changed = true;
    LOG(INFO) << "Cleared the local aggregate data storage use of the DEPRECATED_by_system_profile "
                 "field.";
  }

  for (auto& [report_id, report] : *metric.mutable_by_report_id()) {
    if (report.has_daily()) {
      uint32_t last_day_index = report.daily().last_day_index();
      for (auto& [day_index, event_code_aggregate] :
           *report.mutable_daily()->mutable_by_day_index()) {
        for (EventCodesAggregateData& data : *event_code_aggregate.mutable_by_event_code()) {
          // Migration from deprecated_at_least_once boolean to new AtLeastOnce message.
          if (data.data().deprecated_at_least_once()) {
            changed = true;
            data.mutable_data()->clear_deprecated_at_least_once();
            data.mutable_data()->mutable_at_least_once()->set_at_least_once(true);
            data.mutable_data()->mutable_at_least_once()->set_last_day_index(last_day_index);
            LOG(INFO) << "Migrated the local aggregate data to use the new AtLeastOnce "
                         "message for report: "
                      << report_id;
          }
        }
      }
    }
    if (report.has_hourly()) {
      for (auto& [hour_id, event_code_aggregate] : *report.mutable_hourly()->mutable_by_hour_id()) {
        for (EventCodesAggregateData& data : *event_code_aggregate.mutable_by_event_code()) {
          // Migration from deprecated_at_least_once boolean to new AtLeastOnce message.
          if (data.data().deprecated_at_least_once()) {
            changed = true;
            data.mutable_data()->clear_deprecated_at_least_once();
            data.mutable_data()->mutable_at_least_once()->set_at_least_once(true);
            LOG(INFO) << "Migrated the local aggregate data to use the new AtLeastOnce "
                         "message for report: "
                      << report_id;
          }
        }
      }
    }
  }
  return changed;
}

}  // namespace cobalt::local_aggregation
