// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1.1/backfill_manager.h"

#include <chrono>
#include <cstdlib>

#include "src/lib/util/datetime_util.h"
#include "src/local_aggregation_1.1/aggregation_procedures/aggregation_procedure.h"
#include "src/local_aggregation_1.1/local_aggregation.pb.h"
#include "src/registry/metric_definition.pb.h"

namespace cobalt::local_aggregation {

using TimeInfo = AggregationProcedure::TimeInfo;

BackfillManager::BackfillManager(uint32_t total_backfill_window)
    : backstop_days_(total_backfill_window > 0 ? total_backfill_window - 1 : 0) {}

std::vector<TimeInfo> BackfillManager::CalculateBackfill(TimeInfo start_time, TimeInfo end_time,
                                                         MetricDefinition::TimeZonePolicy time_zone,
                                                         bool is_daily) const {
  auto backstop_day = end_time.day_index - backstop_days_;
  if (end_time.day_index < backstop_days_) {
    backstop_day = 0;
  }
  auto backstop_hour = util::DayIndexToHourId(backstop_day);

  std::vector<TimeInfo> backfill;
  if (is_daily) {
    auto start_day_index = std::max(start_time.day_index + 1, backstop_day);

    for (auto day_index = start_day_index; day_index <= end_time.day_index; day_index++) {
      backfill.push_back(TimeInfo::FromDayIndex(day_index));
    }
  } else {
    auto start_hour_id = std::max(start_time.hour_id + 1, backstop_hour);
    auto start_epoch = util::DayIndexToUnixSeconds(backstop_day);
    auto end_epoch = util::DayIndexToUnixSeconds(end_time.day_index + 1);
    for (auto epoch = start_epoch; epoch < end_epoch; epoch += util::kNumUnixSecondsPerHour) {
      auto current_hour_id = util::TimeToHourId(
          std::chrono::system_clock::to_time_t(util::FromUnixSeconds(epoch)), time_zone);

      if (current_hour_id >= start_hour_id && current_hour_id <= end_time.hour_id) {
        backfill.push_back(TimeInfo::FromHourId(current_hour_id));
      }
    }
  }

  return backfill;
}

}  // namespace cobalt::local_aggregation
