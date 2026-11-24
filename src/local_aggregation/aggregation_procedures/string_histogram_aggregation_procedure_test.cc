// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation/aggregation_procedures/string_histogram_aggregation_procedure.h"

#include <gmock/gmock.h>
#include <gtest/gtest.h>

#include "src/lib/util/datetime_util.h"
#include "src/lib/util/hash.h"
#include "src/lib/util/not_null.h"
#include "src/local_aggregation/aggregation_procedures/aggregation_procedure.h"
#include "src/local_aggregation/aggregation_procedures/testing/test_aggregation_procedure.h"
#include "src/local_aggregation/testing/test_registry.cb.h"

namespace cobalt::local_aggregation {

using ::testing::Contains;

class StringHistogramAggregationProcedureTest : public testing::TestAggregationProcedure {
 protected:
  void LogStringEvents(uint32_t hour_id, uint32_t num_event_codes,
                       const std::vector<std::string>& strings, uint64_t system_profile_hash,
                       AggregationProcedure& procedure, ReportAggregate& aggregate) {
    std::unique_ptr<logger::EventRecord> record =
        MakeEventRecord(util::TimeInfo::FromHourId(hour_id));
    StringEvent* event = record->event()->mutable_string_event();
    event->add_event_code(0);
    for (int i = 0; i < num_event_codes; i++) {
      event->set_event_code(0, i);
      for (const std::string& str : strings) {
        event->set_string_value(str);
        procedure.UpdateAggregate(*record, aggregate, system_profile_hash,
                                  util::FromUnixSeconds(util::HourIdToUnixSeconds(hour_id)));
      }
    }
  }

  std::unique_ptr<StringHistogramAggregationProcedure> GetProcedure(uint32_t metric_id,
                                                                    int report_index) {
    return std::make_unique<StringHistogramAggregationProcedure>(
        GetMetricDef(metric_id), GetReportDef(metric_id, report_index));
  }
};

TEST_F(StringHistogramAggregationProcedureTest, UpdateAggregateFF64Works) {
  util::PinnedUniquePtr<AggregationProcedure> procedure(
      GetProcedureFor(kStringMetricMetricId, kStringMetricStringCountsReportIndex));

  ReportAggregate aggregate;
  const uint32_t kNumEventCodes = 100;
  const uint32_t kHourId = 1;
  const uint64_t system_profile_hash = uint64_t{111111};
  const std::vector<std::string> kTestStrings = {
      "Nunc dictum justo ac arcu.",
      "Suspendisse ullamcorper mi vel pulvinar dictum.",
      "Aenean feugiat consectetur vestibulum.",
      "Integer a ullamcorper dolor.",
      "Praesent vel nulla quis metus consectetur aliquam sed ut felis.",
  };
  LogStringEvents(kHourId, kNumEventCodes, kTestStrings, system_profile_hash, *procedure,
                  aggregate);

  ASSERT_EQ(aggregate.hourly().by_hour_id_size(), 1);
  ASSERT_EQ(aggregate.hourly().by_hour_id().at(kHourId).system_profile_aggregates_size(), 1u);
  ASSERT_EQ(aggregate.hourly().by_hour_id().at(kHourId).string_hashes_size(), 0u);
  ASSERT_EQ(aggregate.hourly().by_hour_id().at(kHourId).string_hashes_ff64_size(), 5u);
  const SystemProfileAggregate& system_profile_agg =
      aggregate.hourly().by_hour_id().at(kHourId).system_profile_aggregates(0);
  EXPECT_EQ(system_profile_agg.system_profile_hash(), system_profile_hash);
  ASSERT_EQ(system_profile_agg.by_event_code_size(), kNumEventCodes);
}

// Test that the aggregation period bucket continues to use legacy hash if it has legacy hash
// stored.
//
// TODO(https://fxbug.dev/322409910): Delete this test after clients stop storing legacy hash.
TEST_F(StringHistogramAggregationProcedureTest, UpdateAggregateLegacyWorks) {
  util::PinnedUniquePtr<AggregationProcedure> procedure(
      GetProcedureFor(kStringMetricMetricId, kStringMetricStringCountsReportIndex));

  ReportAggregate aggregate;
  const uint32_t kNumEventCodes = 100;
  const uint32_t kHourId = 1;
  const uint64_t system_profile_hash = uint64_t{111111};
  const std::vector<std::string> kTestStrings = {
      "Nunc dictum justo ac arcu.",
      "Suspendisse ullamcorper mi vel pulvinar dictum.",
      "Aenean feugiat consectetur vestibulum.",
      "Integer a ullamcorper dolor.",
      "Praesent vel nulla quis metus consectetur aliquam sed ut felis.",
  };

  // Mock that legacy hash is already used in the current aggregation period bucket.
  AggregationPeriodBucket bucket;
  bucket.add_string_hashes(util::FarmhashFingerprint(kTestStrings[0]));
  aggregate.mutable_hourly()->mutable_by_hour_id()->insert({kHourId, bucket});

  LogStringEvents(kHourId, kNumEventCodes, kTestStrings, system_profile_hash, *procedure,
                  aggregate);

  ASSERT_EQ(aggregate.hourly().by_hour_id_size(), 1);
  ASSERT_EQ(aggregate.hourly().by_hour_id().at(kHourId).system_profile_aggregates_size(), 1u);
  ASSERT_EQ(aggregate.hourly().by_hour_id().at(kHourId).string_hashes_size(), 5u);
  ASSERT_EQ(aggregate.hourly().by_hour_id().at(kHourId).string_hashes_ff64_size(), 0u);
  const SystemProfileAggregate& system_profile_agg =
      aggregate.hourly().by_hour_id().at(kHourId).system_profile_aggregates(0);
  EXPECT_EQ(system_profile_agg.system_profile_hash(), system_profile_hash);
  ASSERT_EQ(system_profile_agg.by_event_code_size(), kNumEventCodes);
}

TEST_F(StringHistogramAggregationProcedureTest, MergeAggregateDataBothSet) {
  AggregateData data;
  data.mutable_string_histogram()->mutable_histogram()->insert({0, 10});
  data.mutable_string_histogram()->mutable_histogram()->insert({1, 20});
  AggregateData merged_data;
  merged_data.mutable_string_histogram()->mutable_histogram()->insert({1, 30});
  merged_data.mutable_string_histogram()->mutable_histogram()->insert({2, 40});

  std::unique_ptr<StringHistogramAggregationProcedure> procedure =
      GetProcedure(kStringMetricMetricId, kStringMetricStringCountsReportIndex);
  procedure->MergeAggregateData(merged_data, data);

  EXPECT_EQ(merged_data.string_histogram().histogram_size(), 3);
  ASSERT_TRUE(merged_data.string_histogram().histogram().contains(0));
  EXPECT_EQ(merged_data.string_histogram().histogram().at(0), 10);
  ASSERT_TRUE(merged_data.string_histogram().histogram().contains(1));
  EXPECT_EQ(merged_data.string_histogram().histogram().at(1), 50);
  ASSERT_TRUE(merged_data.string_histogram().histogram().contains(2));
  EXPECT_EQ(merged_data.string_histogram().histogram().at(2), 40);
}

TEST_F(StringHistogramAggregationProcedureTest, MergeAggregateDataNeitherSet) {
  AggregateData data;
  AggregateData merged_data;

  std::unique_ptr<StringHistogramAggregationProcedure> procedure =
      GetProcedure(kStringMetricMetricId, kStringMetricStringCountsReportIndex);
  procedure->MergeAggregateData(merged_data, data);

  EXPECT_FALSE(merged_data.has_string_histogram());
  EXPECT_EQ(merged_data.string_histogram().histogram_size(), 0);
}

TEST_F(StringHistogramAggregationProcedureTest, MergeAggregateDataFromSet) {
  AggregateData data;
  data.mutable_string_histogram()->mutable_histogram()->insert({0, 10});
  data.mutable_string_histogram()->mutable_histogram()->insert({1, 20});
  AggregateData merged_data;

  std::unique_ptr<StringHistogramAggregationProcedure> procedure =
      GetProcedure(kStringMetricMetricId, kStringMetricStringCountsReportIndex);
  procedure->MergeAggregateData(merged_data, data);

  EXPECT_EQ(merged_data.string_histogram().histogram_size(), 2);
  ASSERT_TRUE(merged_data.string_histogram().histogram().contains(0));
  EXPECT_EQ(merged_data.string_histogram().histogram().at(0), 10);
  ASSERT_TRUE(merged_data.string_histogram().histogram().contains(1));
  EXPECT_EQ(merged_data.string_histogram().histogram().at(1), 20);
}

TEST_F(StringHistogramAggregationProcedureTest, MergeAggregateDataToSet) {
  AggregateData data;
  AggregateData merged_data;
  merged_data.mutable_string_histogram()->mutable_histogram()->insert({1, 30});
  merged_data.mutable_string_histogram()->mutable_histogram()->insert({2, 40});

  std::unique_ptr<StringHistogramAggregationProcedure> procedure =
      GetProcedure(kStringMetricMetricId, kStringMetricStringCountsReportIndex);
  procedure->MergeAggregateData(merged_data, data);

  EXPECT_EQ(merged_data.string_histogram().histogram_size(), 2);
  ASSERT_TRUE(merged_data.string_histogram().histogram().contains(1));
  EXPECT_EQ(merged_data.string_histogram().histogram().at(1), 30);
  ASSERT_TRUE(merged_data.string_histogram().histogram().contains(2));
  EXPECT_EQ(merged_data.string_histogram().histogram().at(2), 40);
}

TEST_F(StringHistogramAggregationProcedureTest, GenerateObservationFF64Works) {
  util::PinnedUniquePtr<AggregationProcedure> procedure(
      GetProcedureFor(kStringMetricMetricId, kStringMetricStringCountsReportIndex));

  ReportAggregate aggregate;
  const uint32_t kNumEventCodes = 10;
  const uint32_t kEndHourId = 11;
  const uint64_t system_profile_hash = uint64_t{111111};
  const std::vector<std::string> kTestStrings = {
      "Nunc dictum justo ac arcu.",
      "Suspendisse ullamcorper mi vel pulvinar dictum.",
      "Aenean feugiat consectetur vestibulum.",
      "Integer a ullamcorper dolor.",
      "Praesent vel nulla quis metus consectetur aliquam sed ut felis.",
  };
  for (int hour_id = 1; hour_id <= kEndHourId; hour_id += 2) {
    LogStringEvents(hour_id, kNumEventCodes, kTestStrings, system_profile_hash, *procedure,
                    aggregate);
  }

  lib::statusor::StatusOr<std::vector<ObservationAndSystemProfile>> observations_or =
      procedure->GenerateObservations(util::TimeInfo::FromHourId(kEndHourId), aggregate);
  ASSERT_EQ(observations_or.status().error_code(), StatusCode::OK);
  std::vector<ObservationAndSystemProfile> observations = std::move(observations_or).value();

  // Should only generate for kEndHourId
  ASSERT_EQ(observations.size(), 1u);
  EXPECT_EQ(observations[0].system_profile_hash, system_profile_hash);

  ASSERT_EQ(observations[0].observation->string_histogram().string_histograms_size(),
            kNumEventCodes);

  const StringHistogramObservation& histogram = observations[0].observation->string_histogram();

  std::vector<std::string> expected_hashes;
  expected_hashes.reserve(kTestStrings.size());
  for (const std::string& string : kTestStrings) {
    expected_hashes.push_back(util::FarmhashFingerprint64(string));
  }

  for (const IndexHistogram& value : histogram.string_histograms()) {
    for (int i = 0; i < value.bucket_indices_size(); i++) {
      ASSERT_EQ(value.bucket_counts(i), 1);

      ASSERT_THAT(expected_hashes, Contains(histogram.string_hashes_ff64(value.bucket_indices(i))));
    }
  }
  // Check that obsolete aggregates get cleaned up.
  procedure->ObservationsCommitted(aggregate, util::TimeInfo::FromHourId(kEndHourId),
                                   system_profile_hash);
  ASSERT_EQ(aggregate.hourly().by_hour_id_size(), 0);
}

// Test that observation are generated using legacy hash
TEST_F(StringHistogramAggregationProcedureTest, GenerateObservationLegacyWorks) {
  util::PinnedUniquePtr<AggregationProcedure> procedure(
      GetProcedureFor(kStringMetricMetricId, kStringMetricStringCountsReportIndex));

  ReportAggregate aggregate;
  const uint32_t kNumEventCodes = 10;
  const uint32_t kEndHourId = 11;
  const uint64_t system_profile_hash = uint64_t{111111};
  const std::vector<std::string> kTestStrings = {
      "Nunc dictum justo ac arcu.",
      "Suspendisse ullamcorper mi vel pulvinar dictum.",
      "Aenean feugiat consectetur vestibulum.",
      "Integer a ullamcorper dolor.",
      "Praesent vel nulla quis metus consectetur aliquam sed ut felis.",
  };

  // Mock that legacy hash is already used in the kEndHourId aggregation period bucket.
  AggregationPeriodBucket bucket;
  bucket.add_string_hashes(util::FarmhashFingerprint(kTestStrings[0]));
  aggregate.mutable_hourly()->mutable_by_hour_id()->insert({kEndHourId, bucket});

  for (int hour_id = 1; hour_id <= kEndHourId; hour_id += 2) {
    LogStringEvents(hour_id, kNumEventCodes, kTestStrings, system_profile_hash, *procedure,
                    aggregate);
  }

  lib::statusor::StatusOr<std::vector<ObservationAndSystemProfile>> observations_or =
      procedure->GenerateObservations(util::TimeInfo::FromHourId(kEndHourId), aggregate);
  ASSERT_EQ(observations_or.status().error_code(), StatusCode::OK);
  std::vector<ObservationAndSystemProfile> observations = std::move(observations_or).value();

  // Should only generate for kEndHourId
  ASSERT_EQ(observations.size(), 1u);
  EXPECT_EQ(observations[0].system_profile_hash, system_profile_hash);

  ASSERT_EQ(observations[0].observation->string_histogram().string_histograms_size(),
            kNumEventCodes);

  const StringHistogramObservation& histogram = observations[0].observation->string_histogram();

  std::vector<std::string> expected_hashes;
  expected_hashes.reserve(kTestStrings.size());
  for (const std::string& string : kTestStrings) {
    expected_hashes.push_back(util::FarmhashFingerprint(string));
  }

  for (const IndexHistogram& value : histogram.string_histograms()) {
    for (int i = 0; i < value.bucket_indices_size(); i++) {
      ASSERT_EQ(value.bucket_counts(i), 1);

      ASSERT_THAT(expected_hashes, Contains(histogram.string_hashes(value.bucket_indices(i))));
    }
  }
  // Check that obsolete aggregates get cleaned up.
  procedure->ObservationsCommitted(aggregate, util::TimeInfo::FromHourId(kEndHourId),
                                   system_profile_hash);
  ASSERT_EQ(aggregate.hourly().by_hour_id_size(), 0);
}

TEST_F(StringHistogramAggregationProcedureTest, RejectExcessStrings) {
  util::PinnedUniquePtr<AggregationProcedure> procedure(
      GetProcedureFor(kStringMetricMetricId, kStringMetricStringCountsReportIndex));

  ReportAggregate aggregate;
  const uint32_t kNumEventCodes = 10;
  const uint32_t kEndHourId = 11;
  const uint64_t system_profile_hash = uint64_t{111111};
  // The string_buffer_max is 5, this is too many
  const std::vector<std::string> kTestStrings = {
      "Nunc dictum justo ac arcu.",
      "Suspendisse ullamcorper mi vel pulvinar dictum.",
      "Aenean feugiat consectetur vestibulum.",
      "Integer a ullamcorper dolor.",
      "Praesent vel nulla quis metus consectetur aliquam sed ut felis.",
      "Integer quis tortor commodo, rutrum risus.",
      "Nam consectetur velit ac sollicitudin tempus.",
      "Integer ultricies libero quis suscipit lobortis.",
      "Aenean bibendum egestas risus auctor tincidunt.",
      "Sed sit amet scelerisque neque.",
      "Pellentesque dictum quam nec lectus sagittis interdum.",
  };
  for (int hour_id = 1; hour_id <= kEndHourId; hour_id += 2) {
    LogStringEvents(hour_id, kNumEventCodes, kTestStrings, system_profile_hash, *procedure,
                    aggregate);
  }

  lib::statusor::StatusOr<std::vector<ObservationAndSystemProfile>> observations_or =
      procedure->GenerateObservations(util::TimeInfo::FromHourId(kEndHourId), aggregate);
  ASSERT_EQ(observations_or.status().error_code(), StatusCode::OK);
  std::vector<ObservationAndSystemProfile> observations = std::move(observations_or).value();

  // Should only generate for kEndHourId
  ASSERT_EQ(observations.size(), 1u);
  EXPECT_EQ(observations[0].system_profile_hash, system_profile_hash);

  ASSERT_EQ(observations[0].observation->string_histogram().string_histograms_size(),
            kNumEventCodes);

  for (const IndexHistogram& value :
       observations[0].observation->string_histogram().string_histograms()) {
    ASSERT_EQ(value.bucket_counts_size(), 5);
  }
  // Check that obsolete aggregates get cleaned up.
  procedure->ObservationsCommitted(aggregate, util::TimeInfo::FromHourId(kEndHourId),
                                   system_profile_hash);
  ASSERT_EQ(aggregate.hourly().by_hour_id_size(), 0);
}

TEST_F(StringHistogramAggregationProcedureTest, StringBufferMaxDoesNotAllocateEmptyEventVector) {
  ReportDefinition report =
      GetReportDef(kStringMetricMetricId, kStringMetricStringCountsReportIndex);
  report.set_event_vector_buffer_max(2);
  report.set_string_buffer_max(1);
  StringHistogramAggregationProcedure procedure(GetMetricDef(kStringMetricMetricId), report);

  ReportAggregate aggregate;
  const uint32_t kHourId = 11;
  const uint64_t kSystemProfileHash = 111111;
  const std::string kStringA = "Nunc dictum justo ac arcu.";
  const std::string kStringB = "Suspendisse ullamcorper mi vel pulvinar dictum.";

  const auto log_event = [&](const uint32_t event_code, const std::string& value) {
    std::unique_ptr<logger::EventRecord> record =
        MakeEventRecord(util::TimeInfo::FromHourId(kHourId));
    StringEvent* event = record->event()->mutable_string_event();
    event->add_event_code(event_code);
    event->set_string_value(value);
    procedure.UpdateAggregate(*record, aggregate, kSystemProfileHash,
                              util::FromUnixSeconds(util::HourIdToUnixSeconds(kHourId)));
  };

  log_event(1, kStringA);
  log_event(2, kStringB);
  log_event(3, kStringA);

  const AggregationPeriodBucket& bucket = aggregate.hourly().by_hour_id().at(kHourId);
  ASSERT_EQ(bucket.string_hashes_ff64_size(), 1u);
  EXPECT_EQ(bucket.string_hashes_ff64(0), util::FarmhashFingerprint64(kStringA));
  ASSERT_EQ(bucket.system_profile_aggregates_size(), 1u);

  const SystemProfileAggregate& system_profile_agg = bucket.system_profile_aggregates(0);
  ASSERT_EQ(system_profile_agg.by_event_code_size(), 2);
  EXPECT_EQ(system_profile_agg.by_event_code(0).event_codes(0), 1u);
  EXPECT_EQ(system_profile_agg.by_event_code(1).event_codes(0), 3u);

  lib::statusor::StatusOr<std::vector<ObservationAndSystemProfile>> observations_or =
      procedure.GenerateObservations(util::TimeInfo::FromHourId(kHourId), aggregate);
  ASSERT_EQ(observations_or.status().error_code(), StatusCode::OK);
  const std::vector<ObservationAndSystemProfile> observations = std::move(observations_or).value();
  ASSERT_EQ(observations.size(), 1u);
  const StringHistogramObservation& histogram = observations[0].observation->string_histogram();
  ASSERT_EQ(histogram.string_hashes_ff64_size(), 1);
  EXPECT_EQ(histogram.string_hashes_ff64(0), util::FarmhashFingerprint64(kStringA));
  ASSERT_EQ(histogram.string_histograms_size(), 2);
  ASSERT_EQ(histogram.string_histograms(0).event_codes_size(), 1);
  EXPECT_EQ(histogram.string_histograms(0).event_codes(0), 1u);
  ASSERT_EQ(histogram.string_histograms(0).bucket_indices_size(), 1);
  EXPECT_EQ(histogram.string_histograms(0).bucket_indices(0), 0u);
  ASSERT_EQ(histogram.string_histograms(0).bucket_counts_size(), 1);
  EXPECT_EQ(histogram.string_histograms(0).bucket_counts(0), 1);
  ASSERT_EQ(histogram.string_histograms(1).event_codes_size(), 1);
  EXPECT_EQ(histogram.string_histograms(1).event_codes(0), 3u);
  ASSERT_EQ(histogram.string_histograms(1).bucket_indices_size(), 1);
  EXPECT_EQ(histogram.string_histograms(1).bucket_indices(0), 0u);
  ASSERT_EQ(histogram.string_histograms(1).bucket_counts_size(), 1);
  EXPECT_EQ(histogram.string_histograms(1).bucket_counts(0), 1);
}

TEST_F(StringHistogramAggregationProcedureTest, StringBufferMaxZeroDoesNotAllocateBucket) {
  ReportDefinition report =
      GetReportDef(kStringMetricMetricId, kStringMetricStringCountsReportIndex);
  report.set_string_buffer_max(0);
  StringHistogramAggregationProcedure procedure(GetMetricDef(kStringMetricMetricId), report);

  ReportAggregate aggregate;
  const uint32_t kHourId = 11;
  const uint64_t kSystemProfileHash = 111111;
  std::unique_ptr<logger::EventRecord> record =
      MakeEventRecord(util::TimeInfo::FromHourId(kHourId));
  StringEvent* event = record->event()->mutable_string_event();
  event->add_event_code(1);
  event->set_string_value("Nunc dictum justo ac arcu.");

  procedure.UpdateAggregate(*record, aggregate, kSystemProfileHash,
                            util::FromUnixSeconds(util::HourIdToUnixSeconds(kHourId)));
  EXPECT_EQ(aggregate.hourly().by_hour_id_size(), 0);
}

// TODO(https://fxbug.dev/322409910): Delete this test after clients stop storing legacy hash.
TEST_F(StringHistogramAggregationProcedureTest,
       StringBufferMaxLegacyHashDoesNotAllocateEmptyEventVector) {
  ReportDefinition report =
      GetReportDef(kStringMetricMetricId, kStringMetricStringCountsReportIndex);
  report.set_event_vector_buffer_max(2);
  report.set_string_buffer_max(1);
  StringHistogramAggregationProcedure procedure(GetMetricDef(kStringMetricMetricId), report);

  const uint32_t kHourId = 11;
  const uint64_t kSystemProfileHash = 111111;
  const std::string kStringA = "Nunc dictum justo ac arcu.";
  const std::string kStringB = "Suspendisse ullamcorper mi vel pulvinar dictum.";

  ReportAggregate aggregate;
  (*aggregate.mutable_hourly()->mutable_by_hour_id())[kHourId].add_string_hashes(
      util::FarmhashFingerprint(kStringA));

  const auto log_event = [&](const uint32_t event_code, const std::string& value) {
    std::unique_ptr<logger::EventRecord> record =
        MakeEventRecord(util::TimeInfo::FromHourId(kHourId));
    StringEvent* event = record->event()->mutable_string_event();
    event->add_event_code(event_code);
    event->set_string_value(value);
    procedure.UpdateAggregate(*record, aggregate, kSystemProfileHash,
                              util::FromUnixSeconds(util::HourIdToUnixSeconds(kHourId)));
  };

  log_event(1, kStringA);
  log_event(2, kStringB);
  log_event(3, kStringA);

  const AggregationPeriodBucket& bucket = aggregate.hourly().by_hour_id().at(kHourId);
  ASSERT_EQ(bucket.string_hashes_size(), 1);
  EXPECT_EQ(bucket.string_hashes(0), util::FarmhashFingerprint(kStringA));
  EXPECT_EQ(bucket.string_hashes_ff64_size(), 0);
  ASSERT_EQ(bucket.system_profile_aggregates_size(), 1);
  const SystemProfileAggregate& system_profile_agg = bucket.system_profile_aggregates(0);
  ASSERT_EQ(system_profile_agg.by_event_code_size(), 2);
  EXPECT_EQ(system_profile_agg.by_event_code(0).event_codes(0), 1u);
  EXPECT_EQ(system_profile_agg.by_event_code(1).event_codes(0), 3u);
}

TEST_F(StringHistogramAggregationProcedureTest, DroppedExcessStringDoesNotUpdateSelectLastProfile) {
  ReportDefinition report =
      GetReportDef(kStringMetricMetricId, kStringMetricStringCountsReportIndex);
  report.set_system_profile_selection(SELECT_LAST);
  report.set_string_buffer_max(1);
  StringHistogramAggregationProcedure procedure(GetMetricDef(kStringMetricMetricId), report);

  ReportAggregate aggregate;
  const uint32_t kHourId = 11;
  const int64_t kFirstTime = util::HourIdToUnixSeconds(kHourId);
  const int64_t kSecondTime = kFirstTime + 60;
  const uint64_t kFirstProfileHash = 111111;
  const uint64_t kSecondProfileHash = 222222;

  std::unique_ptr<logger::EventRecord> first = MakeEventRecord(util::TimeInfo::FromHourId(kHourId));
  first->event()->mutable_string_event()->add_event_code(1);
  first->event()->mutable_string_event()->set_string_value("Nunc dictum justo ac arcu.");
  procedure.UpdateAggregate(*first, aggregate, kFirstProfileHash,
                            util::FromUnixSeconds(kFirstTime));

  std::unique_ptr<logger::EventRecord> second =
      MakeEventRecord(util::TimeInfo::FromHourId(kHourId));
  second->event()->mutable_string_event()->add_event_code(2);
  second->event()->mutable_string_event()->set_string_value(
      "Suspendisse ullamcorper mi vel pulvinar dictum.");
  procedure.UpdateAggregate(*second, aggregate, kSecondProfileHash,
                            util::FromUnixSeconds(kSecondTime));

  const SystemProfileAggregate& system_profile_agg =
      aggregate.hourly().by_hour_id().at(kHourId).system_profile_aggregates(0);
  EXPECT_EQ(system_profile_agg.system_profile_hash(), kFirstProfileHash);
  EXPECT_EQ(system_profile_agg.last_seen_timestamp(), kFirstTime);
  EXPECT_EQ(system_profile_agg.by_event_code_size(), 1);
}

TEST_F(StringHistogramAggregationProcedureTest, MergeSkipsEmptyEventVectorAggregate) {
  ReportDefinition report =
      GetReportDef(kStringMetricMetricId, kStringMetricStringCountsReportIndex);
  report.set_system_profile_selection(SELECT_LAST);
  StringHistogramAggregationProcedure procedure(GetMetricDef(kStringMetricMetricId), report);

  SystemProfileAggregate merged;
  merged.set_system_profile_hash(111111);
  merged.set_first_seen_timestamp(100);
  merged.set_last_seen_timestamp(100);
  EventCodesAggregateData* valid_entry = merged.add_by_event_code();
  valid_entry->add_event_codes(1);
  (*valid_entry->mutable_data()->mutable_string_histogram()->mutable_histogram())[0] = 2;

  SystemProfileAggregate empty_newer;
  empty_newer.set_system_profile_hash(222222);
  empty_newer.set_first_seen_timestamp(200);
  empty_newer.set_last_seen_timestamp(200);
  EventCodesAggregateData* empty_entry = empty_newer.add_by_event_code();
  empty_entry->add_event_codes(77);
  empty_entry->mutable_data()->mutable_string_histogram();

  procedure.MergeSystemProfileAggregates(merged, empty_newer);
  EXPECT_EQ(merged.system_profile_hash(), 111111u);
  EXPECT_EQ(merged.last_seen_timestamp(), 100u);
  ASSERT_EQ(merged.by_event_code_size(), 1);
  EXPECT_EQ(merged.by_event_code(0).event_codes(0), 1u);
}

TEST_F(StringHistogramAggregationProcedureTest,
       GenerateObservationsSkipsEmptyEventVectorAggregate) {
  std::unique_ptr<StringHistogramAggregationProcedure> procedure =
      GetProcedure(kStringMetricMetricId, kStringMetricStringCountsReportIndex);

  const uint32_t kHourId = 11;
  const uint64_t kSystemProfileHash = 111111;
  ReportAggregate aggregate;
  AggregationPeriodBucket& bucket = (*aggregate.mutable_hourly()->mutable_by_hour_id())[kHourId];
  bucket.add_string_hashes_ff64(util::FarmhashFingerprint64("Nunc dictum justo ac arcu."));

  SystemProfileAggregate* sp1 = bucket.add_system_profile_aggregates();
  sp1->set_system_profile_hash(kSystemProfileHash);
  EventCodesAggregateData* empty_entry = sp1->add_by_event_code();
  empty_entry->add_event_codes(99);
  empty_entry->mutable_data()->mutable_string_histogram();

  EventCodesAggregateData* valid_entry = sp1->add_by_event_code();
  valid_entry->add_event_codes(1);
  (*valid_entry->mutable_data()->mutable_string_histogram()->mutable_histogram())[0] = 2;

  lib::statusor::StatusOr<std::vector<ObservationAndSystemProfile>> observations_or =
      procedure->GenerateObservations(util::TimeInfo::FromHourId(kHourId), aggregate);
  ASSERT_EQ(observations_or.status().error_code(), StatusCode::OK);
  const std::vector<ObservationAndSystemProfile> observations = std::move(observations_or).value();
  ASSERT_EQ(observations.size(), 1u);
  const StringHistogramObservation& histogram = observations[0].observation->string_histogram();
  ASSERT_EQ(histogram.string_histograms_size(), 1);
  EXPECT_EQ(histogram.string_histograms(0).event_codes(0), 1u);
}

TEST_F(StringHistogramAggregationProcedureTest, GenerateObservationsReturnsEmptyWhenAllEmpty) {
  std::unique_ptr<StringHistogramAggregationProcedure> procedure =
      GetProcedure(kStringMetricMetricId, kStringMetricStringCountsReportIndex);

  const uint32_t kHourId = 11;
  ReportAggregate aggregate;
  AggregationPeriodBucket& bucket = (*aggregate.mutable_hourly()->mutable_by_hour_id())[kHourId];
  bucket.add_string_hashes_ff64(util::FarmhashFingerprint64("Nunc dictum justo ac arcu."));

  SystemProfileAggregate* sp1 = bucket.add_system_profile_aggregates();
  sp1->set_system_profile_hash(111111);
  EventCodesAggregateData* empty_entry = sp1->add_by_event_code();
  empty_entry->add_event_codes(99);
  empty_entry->mutable_data()->mutable_string_histogram();

  lib::statusor::StatusOr<std::vector<ObservationAndSystemProfile>> observations_or =
      procedure->GenerateObservations(util::TimeInfo::FromHourId(kHourId), aggregate);
  ASSERT_EQ(observations_or.status().error_code(), StatusCode::OK);
  EXPECT_TRUE(observations_or.value().empty());
}

TEST_F(StringHistogramAggregationProcedureTest, GenerateHourlyObservationSkipsEmptyHistogram) {
  std::unique_ptr<StringHistogramAggregationProcedure> procedure =
      GetProcedure(kStringMetricMetricId, kStringMetricStringCountsReportIndex);

  AggregationPeriodBucket bucket;
  bucket.add_string_hashes_ff64(util::FarmhashFingerprint64("Nunc dictum justo ac arcu."));
  EventCodesAggregateData empty_entry;
  empty_entry.add_event_codes(99);
  empty_entry.mutable_data()->mutable_string_histogram();

  AggregateDataToGenerate to_generate(bucket.string_hashes_ff64(), /*use_legacy_hash=*/false);
  to_generate.aggregate_data.emplace_back(empty_entry);
  lib::statusor::StatusOr<std::unique_ptr<Observation>> direct_obs =
      procedure->GenerateHourlyObservation(to_generate);
  ASSERT_EQ(direct_obs.status().error_code(), StatusCode::OK);
  EXPECT_EQ(direct_obs.value(), nullptr);
}

}  // namespace cobalt::local_aggregation
