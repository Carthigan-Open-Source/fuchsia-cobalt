// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1_1/local_aggregation.h"

#include <gmock/gmock.h>
#include <gtest/gtest.h>

#include "absl/strings/escaping.h"
#include "absl/strings/str_cat.h"
#include "src/lib/util/clock.h"
#include "src/lib/util/testing/test_with_files.h"
#include "src/local_aggregation_1_1/aggregation_procedures/aggregation_procedure.h"
#include "src/local_aggregation_1_1/testing/report_all_test_registry_default_system_profile_selection.cb.h"
#include "src/local_aggregation_1_1/testing/report_all_test_registry_with_report_all_set.cb.h"
#include "src/local_aggregation_1_1/testing/test_registry.cb.h"
#include "src/logger/event_record.h"
#include "src/logger/logger_test_utils.h"
#include "src/logger/observation_writer.h"
#include "src/logger/project_context_factory.h"
#include "src/observation_store/observation_store_internal.pb.h"
#include "src/pb/metadata_builder.h"
#include "src/registry/project.pb.h"
#include "src/system_data/client_secret.h"
#include "src/system_data/fake_system_data.h"

namespace cobalt::local_aggregation {
using ::testing::Contains;
using ::testing::ContainsRegex;
using ::testing::HasSubstr;
using ::testing::Not;
using TimeInfo = util::TimeInfo;

namespace {

std::unique_ptr<CobaltRegistry> GetRegistry(const std::string& registryBase64) {
  std::string bytes;
  if (!absl::Base64Unescape(registryBase64, &bytes)) {
    LOG(ERROR) << "Unable to decode Base64 String";
    return nullptr;
  }

  auto registry = std::make_unique<CobaltRegistry>();
  if (!registry->ParseFromString(bytes)) {
    LOG(ERROR) << "Unable to parse registry from bytes";
    return nullptr;
  }

  return registry;
}

}  // namespace

class LocalAggregationTest : public util::testing::TestWithFiles {
 private:
  void SetUp() override {
    TestWithFiles::SetUp();
    global_project_context_factory_ =
        std::make_unique<logger::ProjectContextFactory>(GetRegistry(kCobaltRegistryBase64));
    metadata_builder_ =
        std::make_unique<MetadataBuilder>(&system_data_, system_data_cache_path(), fs());
  }

 protected:
  std::unique_ptr<LocalAggregation> MakeLocalAggregation(
      const logger::ObservationWriter* observation_writer,
      cobalt::StorageQuotas storage_quotas = cobalt::kDefaultStorageQuotas) {
    CobaltConfig cfg = {.storage_quotas = storage_quotas,
                        .local_aggregate_store_dir = local_aggregation_store_path(),
                        .client_secret = system_data::ClientSecret::GenerateNewSecret()};

    return std::make_unique<LocalAggregation>(cfg, global_project_context_factory_.get(),
                                              metadata_builder_.get(), fs(), observation_writer);
  }

  void OverrideRegistry(const std::string& registryBase64) {
    global_project_context_factory_ =
        std::make_unique<logger::ProjectContextFactory>(GetRegistry(registryBase64));
  }

  std::shared_ptr<const logger::ProjectContext> GetProjectContext() {
    return global_project_context_factory_->NewProjectContext(kCustomerId, kProjectId);
  }

  system_data::FakeSystemData system_data_;

 private:
  std::unique_ptr<logger::ProjectContextFactory> global_project_context_factory_;
  std::unique_ptr<MetadataBuilder> metadata_builder_;
};

TEST_F(LocalAggregationTest, AddEventWorks) {
  logger::testing::FakeObservationStore test_writer;
  logger::ObservationWriter observation_writer(&test_writer, nullptr);
  auto aggregation = MakeLocalAggregation(&observation_writer);

  ASSERT_THAT(fs()->ListFiles(absl::StrCat(local_aggregation_store_path(), "/", kCustomerId, "/",
                                           kProjectId))
                  .ConsumeValueOrDie(),
              Not(Contains(absl::StrCat(kOccurrenceMetricMetricId))));

  auto record = logger::EventRecord::MakeEventRecord(GetProjectContext(), kOccurrenceMetricMetricId)
                    .ValueOrDie();
  record->event()->mutable_occurrence_event();
  aggregation->AddEvent(*record);

  ASSERT_THAT(fs()->ListFiles(absl::StrCat(local_aggregation_store_path(), "/", kCustomerId, "/",
                                           kProjectId))
                  .ConsumeValueOrDie(),
              Contains(absl::StrCat(kOccurrenceMetricMetricId)));
}

TEST_F(LocalAggregationTest, DisableWorks) {
  logger::testing::FakeObservationStore test_writer;
  logger::ObservationWriter observation_writer(&test_writer, nullptr);
  auto aggregation = MakeLocalAggregation(&observation_writer);
  aggregation->Disable(true);

  // Check that the no data is present.
  ASSERT_THAT(fs()->ListFiles(absl::StrCat(local_aggregation_store_path(), "/", kCustomerId, "/",
                                           kProjectId))
                  .ConsumeValueOrDie(),
              Not(Contains(absl::StrCat(kOccurrenceMetricMetricId))));

  auto record = logger::EventRecord::MakeEventRecord(GetProjectContext(), kOccurrenceMetricMetricId)
                    .ValueOrDie();
  record->event()->mutable_occurrence_event();
  aggregation->AddEvent(*record);

  // Check that the data still isn't present.
  ASSERT_THAT(fs()->ListFiles(absl::StrCat(local_aggregation_store_path(), "/", kCustomerId, "/",
                                           kProjectId))
                  .ConsumeValueOrDie(),
              Not(Contains(absl::StrCat(kOccurrenceMetricMetricId))));
}

TEST_F(LocalAggregationTest, GenerateObservationsWorks) {
  std::shared_ptr<const logger::ProjectContext> project_context = GetProjectContext();
  const MetricDefinition* metric = project_context->GetMetric(kOccurrenceMetricMetricId);
  // This test assumes that this metric has no reports with added privacy.
  for (const ReportDefinition& report : metric->reports()) {
    ASSERT_EQ(ReportDefinition::NO_ADDED_PRIVACY, report.privacy_level());
  }

  logger::testing::FakeObservationStore test_writer;
  logger::ObservationWriter observation_writer(&test_writer, nullptr);
  std::unique_ptr<LocalAggregation> aggregation = MakeLocalAggregation(&observation_writer);

  auto record =
      logger::EventRecord::MakeEventRecord(project_context, kOccurrenceMetricMetricId).ValueOrDie();
  record->event()->mutable_occurrence_event()->set_count(1);
  record->event()->set_day_index(1);
  record->event()->set_hour_id(1);
  ASSERT_TRUE(aggregation->AddEvent(*record).ok());
  ASSERT_TRUE(aggregation->AddEvent(*record).ok());
  ASSERT_TRUE(aggregation->AddEvent(*record).ok());
  ASSERT_TRUE(aggregation->AddEvent(*record).ok());

  aggregation->GenerateAggregatedObservations(TimeInfo::FromHourId(1), TimeInfo::FromHourId(1));

  ASSERT_EQ(test_writer.num_observations_added(), 2);
  ASSERT_EQ(test_writer.metadata_received[0]->customer_id(), kCustomerId);
  std::unique_ptr<observation_store::StoredObservation> last_stored_observation =
      std::move(test_writer.messages_received[0]);
  ASSERT_TRUE(last_stored_observation->has_unencrypted());

  Observation last_observation = last_stored_observation->unencrypted();
  ASSERT_TRUE(last_observation.has_integer());
  ASSERT_GT(last_observation.integer().values_size(), 0);
  ASSERT_EQ(last_observation.integer().values(0).value(), 4);
}

// TODO(fxbug.dev/87271): Re-enable once REPORT_ALL is re-implemented.
TEST_F(LocalAggregationTest, DISABLED_MigrateToReportAll) {
  OverrideRegistry(report_all_test::default_system_profile_selection::kRegistryBase64);
  std::shared_ptr<const logger::ProjectContext> project_context = GetProjectContext();
  system_data_.SetChannel(absl::StrCat("Channel 1"));

  logger::testing::FakeObservationStore test_writer;
  logger::ObservationWriter observation_writer(&test_writer, nullptr);
  std::unique_ptr<LocalAggregation> aggregation = MakeLocalAggregation(&observation_writer);

  {
    auto record =
        logger::EventRecord::MakeEventRecord(
            project_context,
            report_all_test::default_system_profile_selection::kOccurrenceMetricReportAllMetricId)
            .ValueOrDie();
    record->event()->mutable_occurrence_event()->set_count(1);
    record->event()->set_day_index(1);
    record->event()->set_hour_id(1);

    system_data_.SetChannel(absl::StrCat("Channel 1"));
    ASSERT_TRUE(aggregation->AddEvent(*record).ok());
    system_data_.SetChannel(absl::StrCat("Channel 2"));
    ASSERT_TRUE(aggregation->AddEvent(*record).ok());
  }

  OverrideRegistry(report_all_test::with_report_all_set::kRegistryBase64);
  project_context = GetProjectContext();
  aggregation = MakeLocalAggregation(&observation_writer);
  {
    auto record = logger::EventRecord::MakeEventRecord(
                      project_context,
                      report_all_test::with_report_all_set::kOccurrenceMetricReportAllMetricId)
                      .ValueOrDie();
    record->event()->mutable_occurrence_event()->set_count(1);
    record->event()->set_day_index(1);
    record->event()->set_hour_id(1);

    system_data_.SetChannel(absl::StrCat("Channel 1"));
    ASSERT_TRUE(aggregation->AddEvent(*record).ok());
    system_data_.SetChannel(absl::StrCat("Channel 2"));
    ASSERT_TRUE(aggregation->AddEvent(*record).ok());
  }

  aggregation->GenerateAggregatedObservations(TimeInfo::FromDayIndex(1), TimeInfo::FromDayIndex(1));

  EXPECT_EQ(test_writer.num_observations_added(), 2);
  EXPECT_EQ(test_writer.metadata_received[0]->customer_id(), kCustomerId);
  size_t i = 0;
  for (const std::unique_ptr<observation_store::StoredObservation>& obs :
       test_writer.messages_received) {
    ASSERT_TRUE(obs->has_unencrypted());

    Observation observation = obs->unencrypted();
    ASSERT_TRUE(observation.has_integer());
    ASSERT_GT(observation.integer().values_size(), 0);
    std::string chan = test_writer.metadata_received[i]->system_profile().channel();
    if (chan == "Channel 1") {
      // The first two metrics will be logged to the non partitioned data portion. When the
      // migration happens, those two will be moved to whatever value the SystemProfile currently
      // holds. Thus 2 ungrouped + 1 grouped = 3
      EXPECT_EQ(observation.integer().values(0).value(), 3);
    } else if (chan == "Channel 2") {
      EXPECT_EQ(observation.integer().values(0).value(), 1);
    } else {
      FAIL() << "Saw unexpected channel name: " << chan;
    }
    ++i;
  }
}

// TODO(fxbug.dev/87271): Re-enable once REPORT_ALL is re-implemented.
TEST_F(LocalAggregationTest, DISABLED_ReportAllWorks) {
  const int32_t kNumPartitions = 15;
  OverrideRegistry(report_all_test::with_report_all_set::kRegistryBase64);
  std::shared_ptr<const logger::ProjectContext> project_context = GetProjectContext();

  logger::testing::FakeObservationStore test_writer;
  logger::ObservationWriter observation_writer(&test_writer, nullptr);
  std::unique_ptr<LocalAggregation> aggregation = MakeLocalAggregation(&observation_writer);

  auto record =
      logger::EventRecord::MakeEventRecord(
          project_context, report_all_test::with_report_all_set::kOccurrenceMetricReportAllMetricId)
          .ValueOrDie();
  record->event()->mutable_occurrence_event()->set_count(1);
  record->event()->set_day_index(1);
  record->event()->set_hour_id(1);
  for (int32_t i = 1; i <= kNumPartitions; i++) {
    for (int32_t j = i; j <= kNumPartitions; j++) {
      system_data_.SetChannel(absl::StrCat("Channel ", j));
      ASSERT_TRUE(aggregation->AddEvent(*record).ok());
    }
  }

  aggregation->GenerateAggregatedObservations(TimeInfo::FromDayIndex(1), TimeInfo::FromDayIndex(1));

  ASSERT_EQ(test_writer.num_observations_added(), kNumPartitions);
  ASSERT_EQ(test_writer.metadata_received[0]->customer_id(), kCustomerId);
  size_t i = 0;
  for (const std::unique_ptr<observation_store::StoredObservation>& obs :
       test_writer.messages_received) {
    ASSERT_TRUE(obs->has_unencrypted());

    Observation observation = obs->unencrypted();
    ASSERT_TRUE(observation.has_integer());
    ASSERT_GT(observation.integer().values_size(), 0);

    std::string channel = test_writer.metadata_received[i]->system_profile().channel();
    int channel_number = std::stoi(channel.substr(channel.find(' ')));
    ASSERT_EQ(observation.integer().values(0).value(), channel_number);
    ++i;
  }
}

TEST_F(LocalAggregationTest, StorageQuotasWork) {
  logger::testing::FakeObservationStore test_writer;
  logger::ObservationWriter observation_writer(&test_writer, nullptr);
  std::unique_ptr<LocalAggregation> aggregation =
      MakeLocalAggregation(&observation_writer, {
                                                    .per_project_reserved_bytes = 60,
                                                    .total_capacity_bytes = 120,
                                                });

  auto record =
      logger::EventRecord::MakeEventRecord(GetProjectContext(), kIntegerHistogramMetricMetricId)
          .ValueOrDie();
  ::cobalt::HistogramBucket* bucket =
      record->event()->mutable_integer_histogram_event()->add_buckets();
  bucket->set_count(100);
  record->event()->set_day_index(1);
  record->event()->set_hour_id(1);

  // Add entries to the histogram, until its size exceeds the per_project_reserved_bytes.
  int num_to_slush = 0;
  while (aggregation->SlushUsed() == 0) {
    bucket->set_index(num_to_slush);
    ASSERT_TRUE(aggregation->AddEvent(*record).ok());
    num_to_slush++;
  }

  // Must have stored at least a couple events successfully before exceeding
  // per_project_reserved_bytes.
  ASSERT_GT(num_to_slush, 2);

  // We should be able to add another num_to_slush events successfully.
  for (int i = 0; i < num_to_slush; i++) {
    bucket->set_index(i + num_to_slush);
    ASSERT_TRUE(aggregation->AddEvent(*record).ok());
  }

  bool failure_occurred = false;
  util::Status last_status;
  // Add another 8 events, it should fail on one of these.
  for (int i = 0; i < 8; i++) {
    bucket->set_index(num_to_slush * 2 + i);
    last_status = aggregation->AddEvent(*record);
    if (last_status.error_code() == util::StatusCode::RESOURCE_EXHAUSTED) {
      failure_occurred = true;
    }
  }

  ASSERT_TRUE(failure_occurred);
  ASSERT_THAT(last_status.error_details(), HasSubstr("per_project_reserved_bytes=60"));
  ASSERT_THAT(last_status.error_details(), ContainsRegex("project_bytes=1.."));
  ASSERT_THAT(last_status.error_details(), HasSubstr("SlushSize=60"));
  ASSERT_THAT(last_status.error_details(), ContainsRegex("SlushUsed=6."));
}

TEST_F(LocalAggregationTest, CrashesIfTooManyBytes) {
  logger::testing::FakeObservationStore test_writer;
  logger::ObservationWriter observation_writer(&test_writer, nullptr);
  ASSERT_DEATH(std::unique_ptr<LocalAggregation> aggregation =
                   MakeLocalAggregation(&observation_writer,
                                        {
                                            .per_project_reserved_bytes = 120,
                                            .total_capacity_bytes = 100,
                                        }),
               "There is no space in slush");
}

}  // namespace cobalt::local_aggregation
