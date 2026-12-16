// Copyright 2018 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/logger/logger.h"

#include <map>
#include <memory>
#include <string>
#include <vector>

#include <google/protobuf/text_format.h>
#include <google/protobuf/util/message_differencer.h>
#include <gtest/gtest.h>

#include "src/lib/util/datetime_util.h"
#include "src/lib/util/encrypted_message_util.h"
#include "src/lib/util/hash.h"
#include "src/lib/util/testing/clock_fakes.h"
#include "src/lib/util/testing/test_with_files.h"
#include "src/local_aggregation/testing/test_local_aggregation.h"
#include "src/logger/fake_logger.h"
#include "src/logger/logger_test_utils.h"
#include "src/observation_store/fake_observation_store.h"
#include "src/system_data/client_secret.h"
#include "src/system_data/fake_system_data.h"
// Generated from all_reports_test_registry.yaml
// Namespace: cobalt::logger::testing::all_report_types
#include "src/logger/test_registries/all_report_types_test_registry.cb.h"
// Generated from test_registry.yaml
// Namespace: cobalt::logger::testing::cobalt_new
#include "src/logger/test_registries/test_registry.cb.h"

namespace cobalt::logger {

using local_aggregation::TestLocalAggregation;
using observation_store::testing::FakeObservationStore;
using testing::CheckNumericEventObservations;
using testing::ExpectedReportParticipationObservations;
using testing::GetTestProject;
using testing::GetTestProjectContextFactory;
using testing::TestUpdateRecipient;
using util::EncryptedMessageMaker;
using util::TimeToDayIndex;
using util::TimeToHourId;
using util::testing::FakeCivilTimeConverter;
using util::testing::FakeValidatedClock;
using util::testing::IncrementingBootClock;
using util::testing::IncrementingSystemClock;

namespace {
// Number of seconds in a day
constexpr int kDay = 60 * 60 * 24;
// Number of seconds in an ideal year
constexpr int kYear = kDay * 365;

// Verifies the hourly observations emitted for NewLoginModuleFrameRate (FLEETWIDE_MEANS and
// FLEETWIDE_HISTOGRAMS). NewLoginModuleFrameRate_PerDevice (UNIQUE_DEVICE_NUMERIC_STATS) is a
// daily report whose local_aggregation_period is unset in the test registry, so only the two
// hourly reports emit.
::testing::AssertionResult CheckLoginModuleFrameRateObservations(
    const std::vector<uint32_t>& expected_event_codes, int64_t expected_value,
    uint32_t expected_bucket_index, FakeObservationStore& store,
    TestUpdateRecipient* update_recipient) {
  const std::vector<uint32_t> expected_report_ids = {
      testing::all_report_types::kNewLoginModuleFrameRateNewLoginModuleFrameRateAggregatedReportId,
      testing::all_report_types::kNewLoginModuleFrameRateNewLoginModuleFrameRateHistogramReportId};
  std::vector<Observation> observations(expected_report_ids.size());
  if (!testing::FetchObservations(&observations, expected_report_ids, store, update_recipient)) {
    return ::testing::AssertionFailure() << "Failed to fetch expected observations";
  }

  // Report 0: FLEETWIDE_MEANS -> SumAndCountObservation.
  if (!observations[0].has_sum_and_count() ||
      observations[0].sum_and_count().sums_and_counts_size() != 1) {
    return ::testing::AssertionFailure() << "Expected 1 SumAndCount entry";
  }
  const SumAndCountObservation::SumAndCount& sum_and_count =
      observations[0].sum_and_count().sums_and_counts(0);
  if (std::vector<uint32_t>(sum_and_count.event_codes().begin(),
                            sum_and_count.event_codes().end()) != expected_event_codes) {
    return ::testing::AssertionFailure() << "Unexpected event_codes in SumAndCountObservation";
  }
  if (sum_and_count.sum() != expected_value || sum_and_count.count() != 1u) {
    return ::testing::AssertionFailure()
           << "Expected sum=" << expected_value << " count=1, got sum=" << sum_and_count.sum()
           << " count=" << sum_and_count.count();
  }

  // Report 1: FLEETWIDE_HISTOGRAMS -> IndexHistogramObservation.
  if (!observations[1].has_index_histogram() ||
      observations[1].index_histogram().index_histograms_size() != 1) {
    return ::testing::AssertionFailure() << "Expected 1 IndexHistogram entry";
  }
  const IndexHistogram& histogram = observations[1].index_histogram().index_histograms(0);
  if (std::vector<uint32_t>(histogram.event_codes().begin(), histogram.event_codes().end()) !=
      expected_event_codes) {
    return ::testing::AssertionFailure() << "Unexpected event_codes in IndexHistogramObservation";
  }
  if (histogram.bucket_indices_size() != 1 || histogram.bucket_counts_size() != 1 ||
      histogram.bucket_indices(0) != expected_bucket_index || histogram.bucket_counts(0) != 1) {
    return ::testing::AssertionFailure()
           << "Unexpected histogram bucket in IndexHistogramObservation";
  }

  return ::testing::AssertionSuccess();
}

}  // namespace

class LoggerTest : public util::testing::TestWithFiles {
 protected:
  void SetUp() override { SetUpFromMetrics(testing::all_report_types::kCobaltRegistryBase64); }

  // Set up LoggerTest using a base64-encoded registry.
  void SetUpFromMetrics(const std::string& registry_base64) {
    MakeTestFolder();

    // Create a mock clock which does not increment by default when called.  Set
    // the time to 10 years and 6 hours after the start of Unix time so that the
    // start date of any aggregation window falls after the start of time.
    start_time_ =
        std::chrono::system_clock::time_point(std::chrono::seconds((10 * kYear) + (6 * 3600)));
    mock_clock_ = std::make_unique<IncrementingSystemClock>(std::chrono::system_clock::duration(0));
    mock_clock_->set_time(start_time_);
    validated_clock_ = std::make_unique<FakeValidatedClock>(mock_clock_.get());
    validated_clock_->SetAccurate(true);
    // Set the test local time converter to switch time zones 1 hour after `start_time_`.
    // This should only affect metrics with the OTHER_TIME_ZONE TimeZonePolicy.
    civil_time_converter_ = std::make_unique<FakeCivilTimeConverter>(
        /*start_utc_offset=*/-8, /*start_isdst=*/false, /*end_utc_offset=*/-7, /*end_isdst=*/true,
        /*threshold=*/start_time_ + util::kOneHour);

    observation_store_ = std::make_unique<FakeObservationStore>();
    update_recipient_ = std::make_unique<TestUpdateRecipient>();
    observation_encrypter_ = EncryptedMessageMaker::MakeUnencrypted().Unwrap();
    observation_writer_ = std::make_unique<ObservationWriter>(
        *observation_store_, update_recipient_.get(), observation_encrypter_.get());

    CobaltConfig cfg = {.client_secret = system_data::ClientSecret::GenerateNewSecret()};

    cfg.local_aggregation_backfill_days = 0;
    cfg.local_aggregate_store_dir = test_folder() + "/local_aggregation_store_dir";

    project_context_factory_ = GetTestProjectContextFactory(registry_base64);

    local_aggregation_ =
        std::make_unique<TestLocalAggregation>(cfg, *project_context_factory_, system_data_, fs(),
                                               *observation_writer_, *civil_time_converter_);
    internal_logger_ = std::make_unique<testing::FakeLogger>();
    internal_metrics_ = InternalMetrics::NewWithLogger(internal_logger_.get(), nullptr).Unwrap();

    undated_event_manager_ = std::make_shared<UndatedEventManager>(
        *local_aggregation_, *observation_writer_, system_data_, *civil_time_converter_,
        std::make_unique<IncrementingBootClock>());

    std::vector<uint32_t> fake_experiment_ids = {123456789, 987654321};
    logger_ = std::make_unique<Logger>(
        util::WrapNotNullUniquePtr(GetTestProject(registry_base64)).value(), *local_aggregation_,
        *observation_writer_, system_data_, validated_clock_.get(), *civil_time_converter_,
        undated_event_manager_, fake_experiment_ids, internal_metrics_.get());
  }

  void TearDown() override { logger_.reset(); }

  // Returns the day index of the current day according to |mock_clock_|, in
  // |time_zone|, without incrementing the clock.
  uint32_t CurrentDayIndex(MetricDefinition::TimeZonePolicy time_zone) {
    return TimeToDayIndex(std::chrono::system_clock::to_time_t(mock_clock_->peek_now()), time_zone);
  }

  // Returns the hour ID of the current time according to |mock_clock_|, in
  // |time_zone|, without incrementing the clock.
  uint32_t CurrentHourId(MetricDefinition::TimeZonePolicy time_zone) {
    return TimeToHourId(std::chrono::system_clock::to_time_t(mock_clock_->peek_now()), time_zone);
  }

  // Clears the FakeObservationStore and resets counts of Observations received
  // by the FakeObservationStore and the TestUpdateRecipient.
  void ResetObservationStore() {
    observation_store_->messages_received.clear();
    observation_store_->metadata_received.clear();
    observation_store_->ResetObservationCounter();
    update_recipient_->invocation_count = 0;
  }

  void GenerateAggregatedObservations(int day_delta) {
    std::chrono::system_clock::time_point time =
        mock_clock_->peek_now() + std::chrono::hours((util::kNumHoursPerDay * day_delta) + 12);
    local_aggregation_->GenerateAggregatedObservations(time);
  }

  void GenerateHourlyAggregatedObservations(int hour_delta) {
    std::chrono::system_clock::time_point time =
        mock_clock_->peek_now() + std::chrono::hours(hour_delta);
    local_aggregation_->GenerateAggregatedObservations(time);
  }

  std::unique_ptr<Logger> logger_;
  std::unique_ptr<testing::FakeLogger> internal_logger_;
  std::unique_ptr<InternalMetrics> internal_metrics_;
  std::unique_ptr<ObservationWriter> observation_writer_;
  std::unique_ptr<FakeObservationStore> observation_store_;
  std::chrono::system_clock::time_point start_time_;
  std::unique_ptr<FakeValidatedClock> validated_clock_;
  std::unique_ptr<FakeCivilTimeConverter> civil_time_converter_;
  std::shared_ptr<UndatedEventManager> undated_event_manager_;
  std::unique_ptr<TestUpdateRecipient> update_recipient_;

  std::unique_ptr<ProjectContextFactory> project_context_factory_;
  std::unique_ptr<TestLocalAggregation> local_aggregation_;
  std::unique_ptr<EncryptedMessageMaker> observation_encrypter_;
  system_data::FakeSystemData system_data_;
  std::unique_ptr<IncrementingSystemClock> mock_clock_;
};

TEST_F(LoggerTest, LogOccurrence) {
  // Use no event codes when the metric has one dimension. Expect kOk.
  EXPECT_EQ(StatusCode::OK,
            logger_
                ->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 303,
                                std::vector<uint32_t>({}))
                .error_code());

  // Generate up until last hour
  GenerateHourlyAggregatedObservations(-1);
  ResetObservationStore();
  // Generate just for this hour
  GenerateHourlyAggregatedObservations(1);

  std::vector<uint32_t> expected_report_ids = {
      testing::all_report_types::kNewReadCacheHitsNewReadCacheHitCountsReportId,
      testing::all_report_types::kNewReadCacheHitsNewReadCacheHitHistogramsReportId,
      testing::all_report_types::kNewReadCacheHitsNewReadCacheHitStatsReportId};
  EXPECT_TRUE(CheckNumericEventObservations(expected_report_ids, 0, "", 303, *observation_store_,
                                            update_recipient_.get()));
  ResetObservationStore();

  // Advance the clock to the next hour.
  mock_clock_->increment_by(std::chrono::hours(1));

  // Use two event codes when the metric has one dimension. Expect StatusCode::INVALID_ARGUMENT.
  EXPECT_EQ(StatusCode::INVALID_ARGUMENT,
            logger_
                ->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 303,
                                std::vector<uint32_t>({43, 44}))
                .error_code());

  // All good, expect OK.
  EXPECT_EQ(StatusCode::OK,
            logger_
                ->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 303,
                                std::vector<uint32_t>({43}))
                .error_code());

  // Generate just for the current (next) hour
  GenerateHourlyAggregatedObservations(1);

  EXPECT_TRUE(CheckNumericEventObservations(expected_report_ids, 43u, "", 303, *observation_store_,
                                            update_recipient_.get()));
}

TEST_F(LoggerTest, LogOccurrenceWithInvalidMetric) {
  // Use no event codes when the metric has one dimension. Expect kOk.
  EXPECT_NE(StatusCode::OK, logger_
                                ->LogOccurrence(100000 /* A metric id that doesn't exist */, 303,
                                                std::vector<uint32_t>({}))
                                .error_code());
}

// Verifies that logging an occurrence with count 0 validates arguments and otherwise drops the
// event without recording or buffering it.
TEST_F(LoggerTest, LogOccurrenceZeroIgnored) {
  validated_clock_->SetAccurate(true);
  EXPECT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 0, {42})
                .error_code());
  EXPECT_EQ(0, local_aggregation_->num_events_added());
  EXPECT_EQ(0, undated_event_manager_->NumSavedEvents());

  validated_clock_->SetAccurate(false);
  EXPECT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 0, {42})
                .error_code());
  EXPECT_EQ(0, local_aggregation_->num_events_added());
  EXPECT_EQ(0, undated_event_manager_->NumSavedEvents());

  validated_clock_->SetAccurate(true);
  EXPECT_EQ(StatusCode::OK,
            logger_
                ->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 0, {42},
                                start_time_)
                .error_code());
  EXPECT_EQ(0, local_aggregation_->num_events_added());

  // Invalid arguments still fail validation even when count is 0.
  EXPECT_EQ(
      StatusCode::INVALID_ARGUMENT,
      logger_->LogOccurrence(100000 /* A metric id that doesn't exist */, 0, {}).error_code());
  EXPECT_EQ(
      StatusCode::INVALID_ARGUMENT,
      logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 0, {43, 44})
          .error_code());
  EXPECT_EQ(
      StatusCode::INVALID_ARGUMENT,
      logger_->LogOccurrence(testing::all_report_types::kNewLoginModuleFrameRateMetricId, 0, {})
          .error_code());
}

TEST_F(LoggerTest, LogInteger) {
  // Generate up until last hour so prior periods are initialized before logging.
  GenerateHourlyAggregatedObservations(-1);
  ResetObservationStore();

  // Use no event codes when the metric has one dimension. Expect StatusCode::OK.
  ASSERT_EQ(StatusCode::OK,
            logger_
                ->LogInteger(testing::all_report_types::kNewLoginModuleFrameRateMetricId, 5123,
                             std::vector<uint32_t>({}))
                .error_code());
  GenerateHourlyAggregatedObservations(1);
  // Linear buckets with floor=0, step_size=1000 place 5123 in bucket index 6.
  EXPECT_TRUE(CheckLoginModuleFrameRateObservations({}, 5123, 6u, *observation_store_,
                                                    update_recipient_.get()));
  ResetObservationStore();

  // Advance the clock to the next hour so the second log falls in an uncommitted hour.
  mock_clock_->increment_by(std::chrono::hours(1));

  // Use two event codes when the metric has one dimension. Expect StatusCode::INVALID_ARGUMENT.
  ASSERT_EQ(StatusCode::INVALID_ARGUMENT,
            logger_
                ->LogInteger(testing::all_report_types::kNewLoginModuleFrameRateMetricId, 5123,
                             std::vector<uint32_t>({45, 46}))
                .error_code());

  // All good.
  ASSERT_EQ(StatusCode::OK,
            logger_
                ->LogInteger(testing::all_report_types::kNewLoginModuleFrameRateMetricId, 5123,
                             std::vector<uint32_t>({45}))
                .error_code());
  GenerateHourlyAggregatedObservations(1);
  EXPECT_TRUE(CheckLoginModuleFrameRateObservations({45u}, 5123, 6u, *observation_store_,
                                                    update_recipient_.get()));
}

TEST_F(LoggerTest, LogIntegerHistogram) {
  GenerateHourlyAggregatedObservations(-1);
  ResetObservationStore();

  const std::vector<uint32_t> indices = {0, 1, 2, 3};
  const std::vector<uint32_t> counts = {100, 101, 102, 103};
  auto histogram = testing::NewHistogram(indices, counts);
  ASSERT_EQ(StatusCode::OK,
            logger_
                ->LogIntegerHistogram(testing::all_report_types::kNewFileSystemWriteTimesMetricId,
                                      std::move(histogram), std::vector<uint32_t>({47}))
                .error_code());
  GenerateHourlyAggregatedObservations(1);

  Observation observation;
  const uint32_t expected_report_id =
      testing::all_report_types::kNewFileSystemWriteTimesNewFileSystemWriteTimesHistogramReportId;
  ASSERT_TRUE(testing::FetchSingleObservation(&observation, expected_report_id, *observation_store_,
                                              update_recipient_.get()));
  ASSERT_TRUE(observation.has_index_histogram());
  ASSERT_EQ(observation.index_histogram().index_histograms_size(), 1);
  const IndexHistogram& histogram_observation = observation.index_histogram().index_histograms(0);
  ASSERT_EQ(histogram_observation.event_codes_size(), 1);
  EXPECT_EQ(histogram_observation.event_codes(0), 47u);
  ASSERT_EQ(static_cast<size_t>(histogram_observation.bucket_indices_size()), indices.size());
  ASSERT_EQ(static_cast<size_t>(histogram_observation.bucket_counts_size()), counts.size());
  std::map<uint32_t, int64_t> actual_buckets;
  for (int i = 0; i < histogram_observation.bucket_indices_size(); ++i) {
    EXPECT_TRUE(actual_buckets
                    .emplace(histogram_observation.bucket_indices(i),
                             histogram_observation.bucket_counts(i))
                    .second);
  }
  const std::map<uint32_t, int64_t> expected_buckets = {{0u, 100}, {1u, 101}, {2u, 102}, {3u, 103}};
  EXPECT_EQ(actual_buckets, expected_buckets);
}

TEST_F(LoggerTest, LogString) {
  GenerateHourlyAggregatedObservations(-1);
  ResetObservationStore();

  // Use a non-zero event code even though the metric does not have any
  // metric dimensions defined. Expect kInvalidArgument.
  ASSERT_EQ(StatusCode::INVALID_ARGUMENT,
            logger_
                ->LogString(testing::all_report_types::kNewComponentMetricId, "component4",
                            std::vector<uint32_t>({44}))
                .error_code());

  // Use a vector of length two even though the metric does not have any
  // metric dimensions defined. Expect kInvalidArgument.
  ASSERT_EQ(StatusCode::INVALID_ARGUMENT,
            logger_
                ->LogString(testing::all_report_types::kNewComponentMetricId, "component4",
                            std::vector<uint32_t>({0, 0}))
                .error_code());

  // Use an empty vector of event codes when the metric does not have any metric
  // dimensions set. This is good.
  ASSERT_EQ(StatusCode::OK, logger_
                                ->LogString(testing::all_report_types::kNewComponentMetricId,
                                            "component4", std::vector<uint32_t>({}))
                                .error_code());

  GenerateHourlyAggregatedObservations(1);

  Observation observation;
  ASSERT_TRUE(testing::FetchSingleObservation(
      &observation, testing::all_report_types::kNewComponentNewComponentHistogramReportId,
      *observation_store_, update_recipient_.get()));
  ASSERT_TRUE(observation.has_string_histogram());
  const StringHistogramObservation& string_histogram = observation.string_histogram();
  ASSERT_EQ(string_histogram.string_hashes_ff64_size(), 1);
  EXPECT_EQ(string_histogram.string_hashes_ff64(0), util::FarmhashFingerprint64("component4"));
  ASSERT_EQ(string_histogram.string_histograms_size(), 1);
  const IndexHistogram& histogram = string_histogram.string_histograms(0);
  EXPECT_EQ(histogram.event_codes_size(), 0);
  ASSERT_EQ(histogram.bucket_indices_size(), 1);
  ASSERT_EQ(histogram.bucket_counts_size(), 1);
  EXPECT_EQ(histogram.bucket_indices(0), 0u);
  EXPECT_EQ(histogram.bucket_counts(0), 1);
}

TEST_F(LoggerTest, TestPausingLogging) {
  ASSERT_EQ(internal_logger_->call_count(), 0);
  ASSERT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42})
                .error_code());
  ASSERT_EQ(internal_logger_->call_count(), 1);
  logger_->PauseInternalLogging();
  ASSERT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42})
                .error_code());
  ASSERT_EQ(internal_logger_->call_count(), 1);
  logger_->ResumeInternalLogging();
  ASSERT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42})
                .error_code());
  ASSERT_EQ(internal_logger_->call_count(), 2);
}

// Tests the events are not sent to the UndatedEventManager.
TEST_F(LoggerTest, AccurateClockEventsLogged) {
  validated_clock_->SetAccurate(true);
  ASSERT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42})
                .error_code());
  // Check that only an Observation is generated, no events are cached.
  ASSERT_EQ(1, local_aggregation_->num_events_added());
  ASSERT_EQ(0, undated_event_manager_->NumSavedEvents());
}

// Tests the diversion of events to the UndatedEventManager.
TEST_F(LoggerTest, InaccurateClockEventsSaved) {
  validated_clock_->SetAccurate(false);
  ASSERT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42})
                .error_code());
  // Check that no immediate Observations were generated, and an event is cached.
  ASSERT_EQ(0, local_aggregation_->num_events_added());
  ASSERT_EQ(1, undated_event_manager_->NumSavedEvents());
}

// Tests the diversion of events to the UndatedEventManager stops once the clock becomes accurate.
TEST_F(LoggerTest, InaccurateClockEventsSavedOnlyWhileClockIsInaccurate) {
  validated_clock_->SetAccurate(false);
  ASSERT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42})
                .error_code());
  // Check that no immediate Observations were generated, and an event is cached.
  ASSERT_EQ(0, local_aggregation_->num_events_added());
  ASSERT_EQ(1, undated_event_manager_->NumSavedEvents());

  // Clock becomes accurate.
  validated_clock_->SetAccurate(true);
  ASSERT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42})
                .error_code());
  // Check that now Observations are generated, the one event is still cached.
  ASSERT_EQ(1, local_aggregation_->num_events_added());
  ASSERT_EQ(1, undated_event_manager_->NumSavedEvents());
}

// Tests the error when the UndatedEventManager was deleted early and the clock is invalid.
TEST_F(LoggerTest, AlreadyDeletedError) {
  validated_clock_->SetAccurate(false);
  // Delete the UndatedEventManager.
  undated_event_manager_.reset();
  // Error is returned because the clock should become accurate if the UndatedEventManager is
  // deleted.
  ASSERT_EQ(StatusCode::FAILED_PRECONDITION,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42})
                .error_code());
  // Check that no immediate Observations were generated, and no events are cached.
  ASSERT_EQ(0, local_aggregation_->num_events_added());
}

// Tests the race condition when the UndatedEventManager is deleted and the clock becomes valid.
TEST_F(LoggerTest, AlreadyDeletedRaceCondition) {
  // Clock is initially invalid, but becomes valid on subsequent attempts.
  validated_clock_->SetAccurate({false, true});
  // Delete the UndatedEventManager.
  undated_event_manager_.reset();
  ASSERT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42})
                .error_code());
  // Check that the immediate Observation was generated.
  ASSERT_EQ(1, local_aggregation_->num_events_added());
}

// Tests the UndatedEventManager forwarding events when it has been flushed before the call to
// Save().
TEST_F(LoggerTest, AlreadyFlushedError) {
  validated_clock_->SetAccurate(false);
  IncrementingSystemClock system_clock(std::chrono::system_clock::duration(0));
  system_clock.set_time(std::chrono::system_clock::time_point(std::chrono::seconds(10 * kYear)));
  undated_event_manager_->Flush(&system_clock, internal_metrics_.get());
  ASSERT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42})
                .error_code());
  // Check that one immediate Observation was generated, and no events are cached.
  ASSERT_EQ(1, local_aggregation_->num_events_added());
  ASSERT_EQ(0, undated_event_manager_->NumSavedEvents());
}

// Tests the race condition when the UndatedEventManager is being flushed while the event is being
// logged.
TEST_F(LoggerTest, ClockBecomesAccurateRaceCondition) {
  // Clock is initially invalid, but becomes valid on subsequent attempts.
  validated_clock_->SetAccurate({false, true});
  IncrementingSystemClock system_clock(std::chrono::system_clock::duration(0));
  system_clock.set_time(std::chrono::system_clock::time_point(std::chrono::seconds(10 * kYear)));
  undated_event_manager_->Flush(&system_clock, internal_metrics_.get());
  ASSERT_EQ(StatusCode::OK,
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42})
                .error_code());
  // Check that an immediate Observation is generated, and no events are cached after Flush.
  ASSERT_EQ(1, local_aggregation_->num_events_added());
  ASSERT_EQ(0, undated_event_manager_->NumSavedEvents());
}

TEST_F(LoggerTest, LogInOtherTimeZone) {
  SetUpFromMetrics(testing::cobalt_new::kCobaltRegistryBase64);

  // The day index of `start_time_` with respect to UTC.
  // Since `start_time_` is 6 hours after midnight UTC, the day index of `start_time_` should be 1
  // less in the initial time zone of `civil_time_converter_` (UTC-8h).
  const uint32_t kUtcStartDayIndex = util::TimePointToDayIndexUtc(start_time_);

  // Log an event at `start_time_`.
  EXPECT_EQ(StatusCode::OK, logger_
                                ->LogOccurrence(testing::cobalt_new::kOccurrenceOtherTzMetricId, 1,
                                                std::vector<uint32_t>({}))
                                .error_code());

  // Generate up until last hour and reset to make sure the store is clear.
  GenerateHourlyAggregatedObservations(-1);
  ResetObservationStore();
  // Generate just for the hour containing `start_time_`.
  GenerateHourlyAggregatedObservations(1);

  ASSERT_EQ(observation_store_->metadata_received.size(), 1);
  ObservationMetadata metadata = *observation_store_->metadata_received.at(0);
  EXPECT_EQ(metadata.day_index(), kUtcStartDayIndex - 1);

  ResetObservationStore();

  // Advance the clock by 7 hours and log an event. The time zone of `civil_time_converter_` is now
  // UTC-7h (with DST), so we should now be logging events with day index equal to
  // `kStartDayIndexUtc`.
  mock_clock_->increment_by(std::chrono::hours(7));
  EXPECT_EQ(StatusCode::OK, logger_
                                ->LogOccurrence(testing::cobalt_new::kOccurrenceOtherTzMetricId, 1,
                                                std::vector<uint32_t>({}))
                                .error_code());

  // Generate for the hour containing the current time.
  GenerateHourlyAggregatedObservations(1);

  ASSERT_EQ(observation_store_->metadata_received.size(), 1);
  metadata = *observation_store_->metadata_received.at(0);
  EXPECT_EQ(metadata.day_index(), kUtcStartDayIndex);
}

class NoValidatedClockLoggerTest : public util::testing::TestWithFiles {
 protected:
  void SetUp() override {
    MakeTestFolder();
    observation_store_ = std::make_unique<FakeObservationStore>();
    update_recipient_ = std::make_unique<TestUpdateRecipient>();
    observation_encrypter_ = EncryptedMessageMaker::MakeUnencrypted().Unwrap();
    observation_writer_ = std::make_unique<ObservationWriter>(
        *observation_store_, update_recipient_.get(), observation_encrypter_.get());
    CobaltConfig cfg = {.client_secret = system_data::ClientSecret::GenerateNewSecret()};
    civil_time_converter_ = std::make_unique<util::UtcTimeConverter>();

    cfg.local_aggregation_backfill_days = 0;
    cfg.local_aggregate_store_dir = test_folder() + "/local_aggregation_store_dir";

    project_context_factory_ =
        GetTestProjectContextFactory(testing::all_report_types::kCobaltRegistryBase64);

    local_aggregation_ =
        std::make_unique<TestLocalAggregation>(cfg, *project_context_factory_, system_data_, fs(),
                                               *observation_writer_, *civil_time_converter_);

    std::vector<uint32_t> empty_experiment_ids = {};
    logger_ = std::make_unique<Logger>(
        util::WrapNotNullUniquePtr(GetTestProject(testing::all_report_types::kCobaltRegistryBase64))
            .value(),
        *local_aggregation_, *observation_writer_, system_data_, *civil_time_converter_,
        empty_experiment_ids);
  }

  void TearDown() override { logger_.reset(); }

  std::unique_ptr<Logger> logger_;
  std::unique_ptr<ObservationWriter> observation_writer_;
  std::unique_ptr<FakeObservationStore> observation_store_;
  std::unique_ptr<TestUpdateRecipient> update_recipient_;
  std::unique_ptr<TestLocalAggregation> local_aggregation_;

 private:
  std::unique_ptr<util::UtcTimeConverter> civil_time_converter_;
  std::unique_ptr<ProjectContextFactory> project_context_factory_;
  std::unique_ptr<EncryptedMessageMaker> observation_encrypter_;
  system_data::FakeSystemData system_data_;
};

// Tests the events are logged to the event loggers.
TEST_F(NoValidatedClockLoggerTest, AccurateClockEventsLogged) {
  ASSERT_EQ(Status::OkStatus(),
            logger_->LogOccurrence(testing::all_report_types::kNewReadCacheHitsMetricId, 1, {42}));
  // Check that an Observation is generated.
  ASSERT_EQ(1, local_aggregation_->num_events_added());
  // Verify a reasonable day index is generated by the logger's system clock.
  ASSERT_GT(local_aggregation_->last_timestamp(),
            std::chrono::system_clock::now() - std::chrono::minutes(1));
}

}  // namespace cobalt::logger
