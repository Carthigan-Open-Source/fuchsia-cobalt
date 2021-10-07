// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_TESTING_TEST_AGGREGATION_PROCEDURE_H_
#define COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_TESTING_TEST_AGGREGATION_PROCEDURE_H_

#include <gtest/gtest.h>

#include "src/lib/util/datetime_util.h"
#include "src/lib/util/testing/test_with_files.h"
#include "src/local_aggregation_1_1/aggregation_procedures/aggregation_procedure.h"
#include "src/local_aggregation_1_1/testing/test_registry.cb.h"
#include "src/logger/event_record.h"
#include "src/logger/project_context_factory.h"

namespace cobalt::local_aggregation::testing {

class TestAggregationProcedure : public util::testing::TestWithFiles {
 public:
  TestAggregationProcedure() {
    global_project_context_factory_ =
        logger::ProjectContextFactory::CreateFromCobaltRegistryBase64(kCobaltRegistryBase64);
  }

  std::unique_ptr<logger::ProjectContext> GetProjectContext() {
    return global_project_context_factory_->NewProjectContext(kCustomerId, kProjectId);
  }

  MetricDefinition GetMetricDef(uint32_t metric_id) {
    current_metric_id_ = metric_id;

    auto project_context =
        global_project_context_factory_->NewProjectContext(kCustomerId, kProjectId);
    return *project_context->GetMetric(metric_id);
  }

  ReportDefinition GetReportDef(uint32_t metric_id, int report_index) {
    current_metric_id_ = metric_id;
    current_report_index_ = report_index;

    return GetMetricDef(metric_id).reports(report_index);
  }

  // TODO(http://fxbug.dev/85571) NOLINTNEXTLINE(bugprone-easily-swappable-parameters)
  std::unique_ptr<AggregationProcedure> GetProcedureFor(uint32_t metric_id, int report_index) {
    current_metric_id_ = metric_id;
    current_report_index_ = report_index;

    const auto& metric = GetMetricDef(current_metric_id_);
    const auto& report = metric.reports(current_report_index_);
    current_event_vector_buffer_max_ = report.event_vector_buffer_max();

    return AggregationProcedure::Get(metric, report);
  }

  std::unique_ptr<logger::EventRecord> MakeEventRecord(util::TimeInfo time_info) {
    auto record = logger::EventRecord::MakeEventRecord(
                      global_project_context_factory_->NewProjectContext(kCustomerId, kProjectId),
                      current_metric_id_)
                      .ValueOrDie();

    record->event()->set_day_index(time_info.day_index);
    record->event()->set_hour_id(time_info.hour_id);

    return record;
  }

  void AddOccurrenceEventsForDay(uint32_t num_events, uint32_t day_index,
                                 AggregationProcedure* procedure, ReportAggregate* aggregate) {
    AddOccurrenceEventsForDayWithCount(num_events, 1, day_index, procedure, aggregate);
  }

  // TODO(http://fxbug.dev/85571) NOLINTNEXTLINE(bugprone-easily-swappable-parameters)
  void AddOccurrenceEventsForDayWithCount(uint32_t num_events, uint64_t count, uint32_t day_index,
                                          AggregationProcedure* procedure,
                                          ReportAggregate* aggregate) {
    auto record = MakeEventRecord(util::TimeInfo::FromDayIndex(day_index));
    auto* event = record->event()->mutable_occurrence_event();
    event->add_event_code(0);
    event->set_count(count);

    for (uint32_t i = 1; i <= num_events; i++) {
      event->set_event_code(0, i);
      for (uint32_t j = 0; j < i; j++) {
        procedure->UpdateAggregate(*record, aggregate);
      }
    }
  }

  void AddOccurrenceEventsForHour(uint32_t num_events, uint32_t hour_id,
                                  AggregationProcedure* procedure, ReportAggregate* aggregate) {
    AddOccurrenceEventsForHourWithCount(num_events, 1, hour_id, procedure, aggregate);
  }

  // TODO(http://fxbug.dev/85571) NOLINTNEXTLINE(bugprone-easily-swappable-parameters)
  void AddOccurrenceEventsForHourWithCount(uint32_t num_events, uint64_t count, uint32_t hour_id,
                                           AggregationProcedure* procedure,
                                           ReportAggregate* aggregate) {
    auto record = MakeEventRecord(util::TimeInfo::FromHourId(hour_id));
    auto* event = record->event()->mutable_occurrence_event();
    event->add_event_code(0);
    event->set_count(count);

    for (uint32_t i = 1; i <= num_events; i++) {
      event->set_event_code(0, i);
      for (uint32_t j = 0; j < i; j++) {
        procedure->UpdateAggregate(*record, aggregate);
      }
    }
  }

  // TODO(http://fxbug.dev/85571) NOLINTNEXTLINE(bugprone-easily-swappable-parameters)
  void AddIntegerEvents(uint32_t num_events, int64_t value, uint32_t hour_id,
                        AggregationProcedure* procedure, ReportAggregate* aggregate) {
    auto record = MakeEventRecord(util::TimeInfo::FromHourId(hour_id));
    IntegerEvent* event = record->event()->mutable_integer_event();
    event->add_event_code(0);
    event->set_value(value);

    for (uint32_t i = 1; i <= num_events; i++) {
      event->set_event_code(0, i);
      for (uint32_t j = 0; j < i; j++) {
        procedure->UpdateAggregate(*record, aggregate);
      }
    }
  }

  static lib::statusor::StatusOr<std::unique_ptr<Observation>> GenerateObservation(
      util::TimeInfo info, AggregationProcedure* procedure, ReportAggregate* aggregate) {
    return procedure->GenerateObservation(info, aggregate);
  }

  [[nodiscard]] uint64_t GetEventVectorBufferMax() const {
    return current_event_vector_buffer_max_;
  }

 private:
  std::unique_ptr<logger::ProjectContextFactory> global_project_context_factory_;
  uint32_t current_metric_id_;
  int current_report_index_;
  uint64_t current_event_vector_buffer_max_;
};

}  // namespace cobalt::local_aggregation::testing

#endif  // COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_TESTING_TEST_AGGREGATION_PROCEDURE_H_
