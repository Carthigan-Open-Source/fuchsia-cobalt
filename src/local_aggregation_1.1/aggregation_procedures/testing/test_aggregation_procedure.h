// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_TESTING_TEST_AGGREGATION_PROCEDURE_H_
#define COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_TESTING_TEST_AGGREGATION_PROCEDURE_H_

#include "src/lib/util/datetime_util.h"
#include "src/local_aggregation_1.1/aggregation_procedures/aggregation_procedure.h"
#include "src/local_aggregation_1.1/testing/test_registry.cb.h"
#include "src/logger/event_record.h"
#include "src/logger/project_context_factory.h"
#include "src/pb/metadata_builder.h"
#include "third_party/googletest/googletest/include/gtest/gtest.h"

namespace cobalt::local_aggregation::testing {

class TestAggregationProcedure : public ::testing::Test {
 public:
  TestAggregationProcedure() {
    global_project_context_factory_ =
        logger::ProjectContextFactory::CreateFromCobaltRegistryBase64(kCobaltRegistryBase64);
  }

  std::unique_ptr<AggregationProcedure> GetProcedureFor(uint32_t metric_id, uint32_t report_index) {
    current_metric_id_ = metric_id;
    current_report_index_ = report_index;

    auto project = global_project_context_factory_->NewProjectContext(kCustomerId, kProjectId);
    const auto* metric = project->GetMetric(current_metric_id_);
    auto report = metric->reports(current_report_index_);

    return AggregationProcedure::Get(*metric, report);
  }

  logger::EventRecord MakeEventRecord(AggregationProcedure::TimeInfo time_info) {
    logger::EventRecord record(
        global_project_context_factory_->NewProjectContext(kCustomerId, kProjectId),
        current_metric_id_);

    record.event()->set_day_index(time_info.day_index);
    record.event()->set_hour_id(time_info.hour_id);

    return record;
  }

  void AddOccurrenceEvents(uint32_t num_events, uint32_t hour_id, AggregationProcedure* procedure,
                           ReportAggregate* aggregate) {
    auto record = MakeEventRecord(AggregationProcedure::TimeInfo::FromHourId(hour_id));
    auto* event = record.event()->mutable_occurrence_event();
    event->add_event_code(0);

    for (uint32_t i = 1; i <= num_events; i++) {
      event->set_event_code(0, i);
      for (uint32_t j = 0; j < i; j++) {
        procedure->UpdateAggregate(record, aggregate);
      }

      ASSERT_EQ(aggregate->hourly().by_hour_id().at(hour_id).by_event_code().at(i).count(), i);
    }
  }

  void AddIntegerEvents(uint32_t num_events, int64_t value, uint32_t hour_id,
                        AggregationProcedure* procedure, ReportAggregate* aggregate) {
    logger::EventRecord record =
        MakeEventRecord(AggregationProcedure::TimeInfo::FromHourId(hour_id));
    IntegerEvent* event = record.event()->mutable_integer_event();
    event->add_event_code(0);
    event->set_value(value);

    for (uint32_t i = 1; i <= num_events; i++) {
      event->set_event_code(0, i);
      for (uint32_t j = 0; j < i; j++) {
        procedure->UpdateAggregate(record, aggregate);
      }

      const SumAndCount& sum_and_count =
          aggregate->hourly().by_hour_id().at(hour_id).by_event_code().at(i).sum_and_count();
      ASSERT_EQ(sum_and_count.count(), i);
      ASSERT_EQ(sum_and_count.sum(), i * value);
    }
  }

  static lib::statusor::StatusOr<std::unique_ptr<Observation>> GenerateObservation(
      AggregationProcedure::TimeInfo info, AggregationProcedure* procedure,
      ReportAggregate* aggregate) {
    auto secret = system_data::ClientSecret::GenerateNewSecret();
    system_data::SystemData system_data("", "", ReleaseStage::GA);
    MetadataBuilder metadata_builder(&system_data);
    logger::Encoder encoder(secret, &metadata_builder);

    return procedure->GenerateObservation(info, &encoder, aggregate);
  }

 private:
  std::unique_ptr<logger::ProjectContextFactory> global_project_context_factory_;
  uint32_t current_metric_id_;
  uint32_t current_report_index_;
};

}  // namespace cobalt::local_aggregation::testing

#endif  // COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_TESTING_TEST_AGGREGATION_PROCEDURE_H_
