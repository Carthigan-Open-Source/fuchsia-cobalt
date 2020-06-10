// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1.1/aggregation_procedures/at_least_once_aggregation_procedure.h"

#include <memory>

#include "src/lib/util/datetime_util.h"
#include "src/local_aggregation_1.1/aggregation_procedures/aggregation_procedure.h"
#include "src/local_aggregation_1.1/testing/test_registry.cb.h"
#include "src/logger/project_context.h"
#include "src/logger/project_context_factory.h"
#include "src/registry/packed_event_codes.h"
#include "src/registry/report_definition.pb.h"
#include "third_party/googletest/googletest/include/gtest/gtest.h"

namespace cobalt::local_aggregation {

// TODO(fxbug.dev/53769): Merge with TestAggregationProcedure.
class AtLeastOnceAggregationProcedureTest : public testing::Test {
 protected:
  void SetUp() override {
    project_context_factory_ =
        logger::ProjectContextFactory::CreateFromCobaltRegistryBase64(kCobaltRegistryBase64);

    project_context_ = GetProjectContext();
  }

  std::unique_ptr<logger::ProjectContext> GetProjectContext() {
    return project_context_factory_->NewProjectContext(kCustomerId, kProjectId);
  }

  logger::EventRecord GetEventRecord(uint32_t metric_id) {
    return logger::EventRecord(GetProjectContext(), metric_id);
  }

  std::unique_ptr<AggregationProcedure> GetProcedure(uint32_t metric_id, uint32_t report_index) {
    return std::make_unique<AtLeastOnceAggregationProcedure>(GetReportDef(metric_id, report_index));
  }

  MetricDefinition GetMetricDef(uint32_t metric_id) {
    return *project_context_->GetMetric(metric_id);
  }

  ReportDefinition GetReportDef(uint32_t metric_id, uint32_t report_index) {
    const auto *metric = project_context_->GetMetric(metric_id);
    return metric->reports(report_index);
  }

  static logger::Encoder GetEncoder() {
    auto secret = system_data::ClientSecret::GenerateNewSecret();
    system_data::SystemData system_data("", "", ReleaseStage::GA);
    return logger::Encoder(secret, &system_data);
  }

 private:
  std::unique_ptr<logger::ProjectContextFactory> project_context_factory_;
  std::unique_ptr<logger::ProjectContext> project_context_;
};

TEST_F(AtLeastOnceAggregationProcedureTest, UpdateAggregate1DayReport) {
  uint32_t metric_id = kOccurrenceMetricMetricId;
  uint32_t report_index = kOccurrenceMetricUniqueDeviceCountsReport1DayReportIndex;

  auto report = GetReportDef(metric_id, report_index);

  auto procedure = GetProcedure(metric_id, report_index);

  const uint32_t kDayIndex = 10000;
  auto record = GetEventRecord(metric_id);
  record.event()->set_day_index(kDayIndex);
  auto *event = record.event()->mutable_occurrence_event();
  event->add_event_code(0);

  ReportAggregate aggregate;
  uint32_t kNumEventCodes = 100;

  for (uint32_t i = 1; i <= kNumEventCodes; i++) {
    event->set_event_code(0, i);
    for (uint32_t j = 0; j < i; j++) {
      procedure->UpdateAggregate(record, &aggregate);
    }
    ASSERT_EQ(aggregate.daily().by_day_index().count(kDayIndex), 1u);
    ASSERT_EQ(aggregate.daily().by_day_index().at(kDayIndex).by_event_code().count(i), 1u);
    ASSERT_TRUE(
        aggregate.daily().by_day_index().at(kDayIndex).by_event_code().at(i).at_least_once());
  }
}

TEST_F(AtLeastOnceAggregationProcedureTest, GenerateObservations1DayReport) {
  uint32_t metric_id = kOccurrenceMetricMetricId;
  uint32_t report_index = kOccurrenceMetricUniqueDeviceCountsReport1DayReportIndex;
  auto procedure = GetProcedure(metric_id, report_index);

  const uint32_t kDayIndex = 10000;
  AggregationProcedure::TimeInfo time_info;
  time_info.day_index = kDayIndex;

  ReportAggregate report_aggregate;
  const uint32_t kNumEventCodes = 100;
  for (uint32_t i = 0; i < kNumEventCodes; i++) {
    (*(*report_aggregate.mutable_daily()->mutable_by_day_index())[kDayIndex]
          .mutable_by_event_code())[i]
        .set_at_least_once(true);
  }

  auto encoder = GetEncoder();
  auto status_or_observations_by_day =
      procedure->GenerateObservations(time_info, &encoder, &report_aggregate);
  ASSERT_TRUE(status_or_observations_by_day.ok());
  auto observations = std::move(status_or_observations_by_day.ValueOrDie());

  // Check that observation has all the data.
  ASSERT_EQ(observations.size(), 1u);
  ASSERT_EQ(observations.count(kDayIndex), 1);
  ASSERT_EQ(observations[kDayIndex].size(), 1u);

  auto obs = observations[kDayIndex][0].get();
  ASSERT_TRUE(obs->has_integer());
  const auto &integer_obs = obs->integer();
  ASSERT_EQ(integer_obs.values_size(), kNumEventCodes);

  std::set<uint32_t> obs_event_codes;
  for (const auto &val : integer_obs.values()) {
    uint32_t packed = config::PackEventCodes(val.event_codes());
    ASSERT_LT(packed, kNumEventCodes);
    obs_event_codes.insert(packed);
    ASSERT_EQ(val.value(), 1);
  }
  ASSERT_EQ(obs_event_codes.size(), kNumEventCodes);

  // Check that obsolete aggregates were cleaned up.
  EXPECT_EQ(report_aggregate.daily().by_day_index().count(kDayIndex), 0u);
}

TEST_F(AtLeastOnceAggregationProcedureTest, GenerateObservations7DaysReport) {
  uint32_t metric_id = kOccurrenceMetricMetricId;
  uint32_t report_index = kOccurrenceMetricUniqueDeviceCountsReport7DaysReportIndex;
  auto procedure = GetProcedure(metric_id, report_index);

  const uint32_t kDayIndex = 10000;
  AggregationProcedure::TimeInfo time_info;
  time_info.day_index = kDayIndex;

  ReportAggregate report_aggregate;
  const uint32_t kNumEventCodes = 7;
  for (uint32_t i = 0; i < kNumEventCodes; i++) {
    (*(*report_aggregate.mutable_daily()->mutable_by_day_index())[kDayIndex - i]
          .mutable_by_event_code())[i]
        .set_at_least_once(true);
  }

  logger::Encoder encoder = GetEncoder();
  auto status_or_observations_by_day =
      procedure->GenerateObservations(time_info, &encoder, &report_aggregate);
  ASSERT_TRUE(status_or_observations_by_day.ok());
  auto observations = std::move(status_or_observations_by_day.ValueOrDie());

  // Check that observation has all the data.
  ASSERT_EQ(observations.size(), 1u);
  ASSERT_EQ(observations.count(kDayIndex), 1);
  ASSERT_EQ(observations[kDayIndex].size(), 1u);

  auto obs = observations[kDayIndex][0].get();
  ASSERT_TRUE(obs->has_integer());
  const auto &integer_obs = obs->integer();
  ASSERT_EQ(integer_obs.values_size(), kNumEventCodes);

  std::set<uint32_t> obs_event_codes;
  for (const auto &val : integer_obs.values()) {
    uint32_t packed = config::PackEventCodes(val.event_codes());
    ASSERT_LT(packed, kNumEventCodes);
    obs_event_codes.insert(packed);
    ASSERT_EQ(val.value(), 1);
  }
  ASSERT_EQ(obs_event_codes.size(), kNumEventCodes);

  // Check that obsolete aggregates were cleaned up.
  EXPECT_EQ(report_aggregate.daily().by_day_index().count(kDayIndex - 6), 0u);
  for (uint32_t day = kDayIndex; day > kDayIndex - 6; --day) {
    EXPECT_EQ(report_aggregate.daily().by_day_index().count(day), 1u);
  }
}

// Test the case where a report with a 7 days window does not have daily aggregates for all days.
TEST_F(AtLeastOnceAggregationProcedureTest, GenerateObservations7DaysReportSomeDaysMissing) {
  uint32_t metric_id = kOccurrenceMetricMetricId;
  uint32_t report_index = kOccurrenceMetricUniqueDeviceCountsReport7DaysReportIndex;
  auto procedure = GetProcedure(metric_id, report_index);

  const uint32_t kDayIndex = 10000;
  AggregationProcedure::TimeInfo time_info;
  time_info.day_index = kDayIndex;

  ReportAggregate report_aggregate;

  (*(*report_aggregate.mutable_daily()->mutable_by_day_index())[kDayIndex]
        .mutable_by_event_code())[1]
      .set_at_least_once(true);

  logger::Encoder encoder = GetEncoder();
  auto status_or_observations_by_day =
      procedure->GenerateObservations(time_info, &encoder, &report_aggregate);
  ASSERT_TRUE(status_or_observations_by_day.ok());
  auto observations = std::move(status_or_observations_by_day.ValueOrDie());

  // Check that observation has all the data.
  ASSERT_EQ(observations.size(), 1u);
  ASSERT_EQ(observations.count(kDayIndex), 1);
  ASSERT_EQ(observations[kDayIndex].size(), 1u);

  auto obs = observations[kDayIndex][0].get();
  ASSERT_TRUE(obs->has_integer());
  const auto &integer_obs = obs->integer();
  ASSERT_EQ(integer_obs.values_size(), 1u);

  EXPECT_EQ(integer_obs.values(0).value(), 1u);
  EXPECT_EQ(config::PackEventCodes(integer_obs.values(0).event_codes()), 1u);

  // Check that the aggregate for the latest day remains in the store.
  EXPECT_EQ(report_aggregate.daily().by_day_index().count(kDayIndex), 1u);
}

// Test the case where no events have been seen for the aggregation period.
TEST_F(AtLeastOnceAggregationProcedureTest, GenerateObservationsNoAggregates) {
  uint32_t metric_id = kOccurrenceMetricMetricId;
  uint32_t report_index = kOccurrenceMetricUniqueDeviceCountsReport1DayReportIndex;
  auto procedure = GetProcedure(metric_id, report_index);

  const uint32_t kDayIndex = 10000;
  AggregationProcedure::TimeInfo time_info;
  time_info.day_index = kDayIndex;

  ReportAggregate report_aggregate;

  logger::Encoder encoder = GetEncoder();
  auto status_or_observations_by_day =
      procedure->GenerateObservations(time_info, &encoder, &report_aggregate);
  ASSERT_TRUE(status_or_observations_by_day.ok());
  auto observations = std::move(status_or_observations_by_day.ValueOrDie());

  // Check that no observation was generated.
  ASSERT_EQ(observations.size(), 0u);
}

}  // namespace cobalt::local_aggregation
