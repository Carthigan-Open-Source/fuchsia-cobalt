// Copyright 2017 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/system_data/system_data.h"

#include <cctype>
#include <cstdint>
#include <optional>
#include <string>
#include <string_view>
#include <vector>

#include <gtest/gtest.h>

#include "src/logger/fake_logger.h"
#include "src/logger/internal_metrics.h"
#include "src/logger/internal_metrics_config.cb.h"
#include "src/pb/common.pb.h"
#include "src/pb/event.pb.h"
#include "src/registry/report_definition.pb.h"

namespace cobalt::system_data {
namespace {

using PreviousChannel =
    logger::SetSoftwareDistributionInfoCalledMigratedMetricDimensionPreviousChannel;
using NewChannel = logger::SetSoftwareDistributionInfoCalledMigratedMetricDimensionNewChannel;

constexpr int64_t kExperimentId1 = 1;
constexpr int64_t kExperimentId2 = 2;
constexpr int64_t kExperimentId3 = 3;
constexpr int64_t kUnusedExperimentId = 999;
constexpr int32_t kCookieBucket = 7;
constexpr int kUnknownSystemProfileField = 999;

SystemProfile MakeFullSystemProfile() {
  SystemProfile profile;
  profile.set_os(SystemProfile::FUCHSIA);
  profile.set_arch(SystemProfile::ARM_64);
  profile.set_board_name("test_board");
  profile.set_product_name("test_product");
  profile.set_system_version("1.2.3");
  profile.set_app_version("4.5.6");
  profile.set_channel("test_channel");
  profile.set_build_type(SystemProfile::ENG);
  profile.add_experiment_ids(kExperimentId1);
  profile.add_experiment_ids(kExperimentId2);
  profile.add_experiment_ids(kExperimentId3);
  profile.set_cookie_bucket(kCookieBucket);
  return profile;
}

void ExpectProfilesEqual(const SystemProfile& expected, const SystemProfile& actual) {
  EXPECT_EQ(actual.os(), expected.os());
  EXPECT_EQ(actual.arch(), expected.arch());
  EXPECT_EQ(actual.board_name(), expected.board_name());
  EXPECT_EQ(actual.product_name(), expected.product_name());
  EXPECT_EQ(actual.system_version(), expected.system_version());
  EXPECT_EQ(actual.app_version(), expected.app_version());
  EXPECT_EQ(actual.channel(), expected.channel());
  EXPECT_EQ(actual.build_type(), expected.build_type());
  EXPECT_EQ(actual.cookie_bucket(), expected.cookie_bucket());
  ASSERT_EQ(actual.experiment_ids_size(), expected.experiment_ids_size());
  for (int i = 0; i < expected.experiment_ids_size(); ++i) {
    EXPECT_EQ(actual.experiment_ids(i), expected.experiment_ids(i));
  }
}

void ExpectSetChannelEvent(const Event& event, NewChannel new_channel,
                           PreviousChannel previous_channel) {
  EXPECT_EQ(event.metric_id(), logger::kSetSoftwareDistributionInfoCalledMigratedMetricId);
  ASSERT_TRUE(event.has_occurrence_event());
  EXPECT_EQ(event.occurrence_event().count(), 1u);
  ASSERT_EQ(event.occurrence_event().event_code_size(), 2);
  EXPECT_EQ(event.occurrence_event().event_code(0), new_channel);
  EXPECT_EQ(event.occurrence_event().event_code(1), previous_channel);
}

#if defined(__x86_64__) || defined(__i386__)
void ExpectValidX86BoardName(std::string_view board_name) {
  if (board_name == "Eve") {
    return;
  }
  constexpr std::string_view kUnknownPrefix = "unknown:0x";
  ASSERT_TRUE(board_name.starts_with(kUnknownPrefix)) << board_name;
  const std::string_view hex_suffix = board_name.substr(kUnknownPrefix.size());
  EXPECT_FALSE(hex_suffix.empty());
  for (const char ch : hex_suffix) {
    EXPECT_TRUE(std::isxdigit(static_cast<unsigned char>(ch))) << board_name;
  }
}
#endif

}  // namespace

TEST(SystemDataTest, BasicTest) {
  const std::vector<int64_t> experiment_ids = {kExperimentId1, kExperimentId2};

  SystemData system_data("test_product", "", GA, "test_version", SystemProfile::ENG,
                         experiment_ids);

#if defined(__ANDROID__)
  EXPECT_EQ(system_data.system_profile().os(), SystemProfile::ANDROID);
#elif defined(__linux__)
  EXPECT_EQ(system_data.system_profile().os(), SystemProfile::LINUX);
#elif defined(__Fuchsia__)
  EXPECT_EQ(system_data.system_profile().os(), SystemProfile::FUCHSIA);
#else
  EXPECT_EQ(system_data.system_profile().os(), SystemProfile::UNKNOWN_OS);
#endif

#if defined(__x86_64__)
  EXPECT_EQ(system_data.system_profile().arch(), SystemProfile::X86_64);
#elif defined(__i386__)
  EXPECT_EQ(system_data.system_profile().arch(), SystemProfile::X86_32);
#elif defined(__aarch64__)
  EXPECT_EQ(system_data.system_profile().arch(), SystemProfile::ARM_64);
#elif defined(__arm__)
  EXPECT_EQ(system_data.system_profile().arch(), SystemProfile::ARM_32);
#else
  EXPECT_EQ(system_data.system_profile().arch(), SystemProfile::UNKNOWN_ARCH);
#endif

  EXPECT_EQ(ReleaseStage::GA, system_data.release_stage());
  EXPECT_EQ(system_data.system_profile().product_name(), "test_product");
  EXPECT_EQ(system_data.system_profile().system_version(), "test_version");

  EXPECT_EQ(system_data.system_profile().app_version(), "<unset>");
  EXPECT_EQ(system_data.system_profile().channel(), "<unset>");

  EXPECT_EQ(system_data.app_version(), "<unset>");
  EXPECT_EQ(system_data.channel(), "<unset>");

  EXPECT_EQ(system_data.system_profile().build_type(), SystemProfile::ENG);

  ASSERT_EQ(system_data.system_profile().experiment_ids_size(), 2);
  EXPECT_EQ(system_data.system_profile().experiment_ids(0), kExperimentId1);
  EXPECT_EQ(system_data.system_profile().experiment_ids(1), kExperimentId2);

#if defined(__x86_64__) || defined(__i386__)
  EXPECT_NE(system_data.system_profile().board_name(), "");
  ExpectValidX86BoardName(system_data.system_profile().board_name());
#elif defined(__aarch64__) || defined(__arm__)
  EXPECT_EQ(system_data.system_profile().board_name(), "Generic ARM");
#else
  EXPECT_EQ(system_data.system_profile().board_name(), "");
#endif
}

TEST(SystemDataTest, DefaultConstructorArgumentsInitializeDefaults) {
  const SystemData system_data("test_product", "test_board", ReleaseStage::FISHFOOD);

  EXPECT_EQ(system_data.release_stage(), ReleaseStage::FISHFOOD);
  EXPECT_EQ(system_data.system_profile().product_name(), "test_product");
  EXPECT_EQ(system_data.system_profile().board_name(), "test_board");
  EXPECT_EQ(system_data.system_profile().system_version(), "");
  EXPECT_EQ(system_data.system_profile().build_type(), SystemProfile::UNKNOWN_TYPE);
  EXPECT_TRUE(system_data.system_profile().experiment_ids().empty());
  EXPECT_EQ(system_data.app_version(), "<unset>");
  EXPECT_EQ(system_data.channel(), "<unset>");
}

TEST(SystemDataTest, BoardNameSuggestionPreserved) {
  const SystemData system_data("test_product", "custom_board", ReleaseStage::DEBUG);
  EXPECT_EQ(system_data.system_profile().board_name(), "custom_board");
}

TEST(SystemDataTest, BoardNameSuggestionPcIsReplacedOnX86) {
  const SystemData system_data("test_product", "pc", ReleaseStage::DEBUG);
#if defined(__x86_64__) || defined(__i386__)
  EXPECT_NE(system_data.system_profile().board_name(), "pc");
  ExpectValidX86BoardName(system_data.system_profile().board_name());
#else
  EXPECT_EQ(system_data.system_profile().board_name(), "pc");
#endif
}

TEST(SystemDataTest, SetAppVersionTest) {
  SystemData system_data("test_product", "", ReleaseStage::DEBUG);
  EXPECT_EQ(system_data.app_version(), "<unset>");
  EXPECT_EQ(system_data.release_stage(), ReleaseStage::DEBUG);
  system_data.SetAppVersion("App version");
  EXPECT_EQ(system_data.app_version(), "App version");
  EXPECT_EQ(system_data.system_profile().app_version(), "App version");
  EXPECT_EQ(system_data.release_stage(), ReleaseStage::DEBUG);
}

TEST(SystemDataTest, SetChannelIgnoresNullopt) {
  SystemData system_data(/*product_name=*/"", /*board_name_suggestion=*/"", ReleaseStage::DEBUG);
  EXPECT_EQ(system_data.channel(), "<unset>");

  system_data.SetChannel(std::nullopt);
  EXPECT_EQ(system_data.channel(), "<unset>");
}

TEST(SystemDataTest, SetChannelEmptyIsUnknown) {
  SystemData system_data(/*product_name=*/"", /*board_name_suggestion=*/"", ReleaseStage::DEBUG);
  EXPECT_EQ(system_data.channel(), "<unset>");

  system_data.SetChannel("");
  EXPECT_EQ(system_data.channel(), "<unknown>");
}

TEST(SystemDataTest, SetChannelWithValue) {
  SystemData system_data(/*product_name=*/"", /*board_name_suggestion=*/"", ReleaseStage::DEBUG);
  EXPECT_EQ(system_data.channel(), "<unset>");

  system_data.SetChannel("Channel");
  EXPECT_EQ(system_data.channel(), "Channel");
}

TEST(SystemDataTest, SetChannelLogsTransitions) {
  logger::testing::FakeLogger logger;
  logger::InternalMetricsImpl internal_metrics(logger, nullptr);
  SystemData system_data(/*product_name=*/"", /*board_name_suggestion=*/"", ReleaseStage::DEBUG);

  system_data.ResetInternalMetrics(&internal_metrics);
  ASSERT_EQ(logger.call_count(), 0u);

  {
    SCOPED_TRACE("Unset -> Unset");
    system_data.SetChannel(std::nullopt);
    EXPECT_EQ(system_data.channel(), "<unset>");
    ASSERT_EQ(logger.call_count(), 1u);
    ExpectSetChannelEvent(logger.last_event_logged(), NewChannel::Unset, PreviousChannel::Unset);
  }
  {
    SCOPED_TRACE("Unset -> Valid");
    system_data.SetChannel("beta");
    EXPECT_EQ(system_data.channel(), "beta");
    ASSERT_EQ(logger.call_count(), 2u);
    ExpectSetChannelEvent(logger.last_event_logged(), NewChannel::Valid, PreviousChannel::Unset);
  }
  {
    SCOPED_TRACE("Valid -> Unset");
    system_data.SetChannel(std::nullopt);
    EXPECT_EQ(system_data.channel(), "beta");
    ASSERT_EQ(logger.call_count(), 3u);
    ExpectSetChannelEvent(logger.last_event_logged(), NewChannel::Unset, PreviousChannel::Valid);
  }
  {
    SCOPED_TRACE("Valid -> Unknown");
    system_data.SetChannel("");
    EXPECT_EQ(system_data.channel(), "<unknown>");
    ASSERT_EQ(logger.call_count(), 4u);
    ExpectSetChannelEvent(logger.last_event_logged(), NewChannel::Unknown, PreviousChannel::Valid);
  }
  {
    SCOPED_TRACE("Unknown -> Unset");
    system_data.SetChannel(std::nullopt);
    EXPECT_EQ(system_data.channel(), "<unknown>");
    ASSERT_EQ(logger.call_count(), 5u);
    ExpectSetChannelEvent(logger.last_event_logged(), NewChannel::Unset, PreviousChannel::Unknown);
  }
  {
    SCOPED_TRACE("Unknown -> Valid");
    system_data.SetChannel("stable");
    EXPECT_EQ(system_data.channel(), "stable");
    ASSERT_EQ(logger.call_count(), 6u);
    ExpectSetChannelEvent(logger.last_event_logged(), NewChannel::Valid, PreviousChannel::Unknown);
  }
  {
    SCOPED_TRACE("Valid -> Valid");
    system_data.SetChannel("canary");
    EXPECT_EQ(system_data.channel(), "canary");
    ASSERT_EQ(logger.call_count(), 7u);
    ExpectSetChannelEvent(logger.last_event_logged(), NewChannel::Valid, PreviousChannel::Valid);
  }
}

TEST(SystemDataTest, ResetInternalMetricsToNullptrStopsLogging) {
  logger::testing::FakeLogger logger;
  logger::InternalMetricsImpl internal_metrics(logger, nullptr);
  SystemData system_data(/*product_name=*/"", /*board_name_suggestion=*/"", ReleaseStage::DEBUG);

  system_data.ResetInternalMetrics(&internal_metrics);
  system_data.SetChannel("beta");
  ASSERT_EQ(logger.call_count(), 1u);

  system_data.ResetInternalMetrics(nullptr);
  system_data.SetChannel("after_reset");
  EXPECT_EQ(system_data.channel(), "after_reset");
  EXPECT_EQ(logger.call_count(), 1u);
}

TEST(SystemDataTest, OverrideSystemProfileUpdatesProfileAndAccessors) {
  SystemData system_data("initial_product", "initial_board", ReleaseStage::GA, "0.1",
                         SystemProfile::USER, {kExperimentId1});
  const SystemProfile override_profile = MakeFullSystemProfile();

  system_data.OverrideSystemProfile(override_profile);

  ExpectProfilesEqual(override_profile, system_data.system_profile());
  EXPECT_EQ(system_data.app_version(), "4.5.6");
  EXPECT_EQ(system_data.channel(), "test_channel");
}

TEST(SystemDataTest, OnChangeCallbacksInvoked) {
  SystemData system_data("initial_product", "initial_board", ReleaseStage::DEBUG);

  int callback1_calls = 0;
  int callback2_calls = 0;
  std::string last_app_version;
  std::string last_channel;
  std::string last_product_name;

  system_data.OnChange([&]() {
    ++callback1_calls;
    last_app_version = system_data.app_version();
    last_channel = system_data.channel();
    last_product_name = system_data.system_profile().product_name();
  });
  system_data.OnChange([&]() { ++callback2_calls; });

  system_data.SetAppVersion("1.0.0");
  EXPECT_EQ(callback1_calls, 1);
  EXPECT_EQ(callback2_calls, 1);
  EXPECT_EQ(last_app_version, "1.0.0");

  system_data.SetChannel("dogfood");
  EXPECT_EQ(callback1_calls, 2);
  EXPECT_EQ(callback2_calls, 2);
  EXPECT_EQ(last_channel, "dogfood");

  system_data.SetChannel(std::nullopt);
  EXPECT_EQ(callback1_calls, 3);
  EXPECT_EQ(callback2_calls, 3);
  EXPECT_EQ(last_channel, "dogfood");

  const SystemProfile override_profile = MakeFullSystemProfile();
  system_data.OverrideSystemProfile(override_profile);
  EXPECT_EQ(callback1_calls, 4);
  EXPECT_EQ(callback2_calls, 4);
  EXPECT_EQ(last_product_name, "test_product");
  EXPECT_EQ(last_app_version, "4.5.6");
  EXPECT_EQ(last_channel, "test_channel");
}

TEST(SystemDataTest, FilteredSystemProfileEmptyFields) {
  const SystemProfile profile_in = MakeFullSystemProfile();
  ReportDefinition report;
  report.add_experiment_id(kExperimentId1);
  report.add_experiment_id(kExperimentId2);

  SystemProfile profile_out;
  SystemData::FilteredSystemProfile(report, profile_in, &profile_out);

  ExpectProfilesEqual(SystemProfile(), profile_out);
}

TEST(SystemDataTest, FilteredSystemProfileSingleFields) {
  const SystemProfile profile_in = MakeFullSystemProfile();

  {
    SCOPED_TRACE("OS");
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::OS);
    SystemProfile expected;
    expected.set_os(profile_in.os());
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, profile_in, &actual);
    ExpectProfilesEqual(expected, actual);
  }
  {
    SCOPED_TRACE("ARCH");
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::ARCH);
    SystemProfile expected;
    expected.set_arch(profile_in.arch());
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, profile_in, &actual);
    ExpectProfilesEqual(expected, actual);
  }
  {
    SCOPED_TRACE("BOARD_NAME");
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::BOARD_NAME);
    SystemProfile expected;
    expected.set_board_name(profile_in.board_name());
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, profile_in, &actual);
    ExpectProfilesEqual(expected, actual);
  }
  {
    SCOPED_TRACE("PRODUCT_NAME");
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::PRODUCT_NAME);
    SystemProfile expected;
    expected.set_product_name(profile_in.product_name());
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, profile_in, &actual);
    ExpectProfilesEqual(expected, actual);
  }
  {
    SCOPED_TRACE("SYSTEM_VERSION");
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::SYSTEM_VERSION);
    SystemProfile expected;
    expected.set_system_version(profile_in.system_version());
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, profile_in, &actual);
    ExpectProfilesEqual(expected, actual);
  }
  {
    SCOPED_TRACE("APP_VERSION");
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::APP_VERSION);
    SystemProfile expected;
    expected.set_app_version(profile_in.app_version());
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, profile_in, &actual);
    ExpectProfilesEqual(expected, actual);
  }
  {
    SCOPED_TRACE("CHANNEL");
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::CHANNEL);
    SystemProfile expected;
    expected.set_channel(profile_in.channel());
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, profile_in, &actual);
    ExpectProfilesEqual(expected, actual);
  }
  {
    SCOPED_TRACE("BUILD_TYPE");
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::BUILD_TYPE);
    SystemProfile expected;
    expected.set_build_type(profile_in.build_type());
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, profile_in, &actual);
    ExpectProfilesEqual(expected, actual);
  }
  {
    SCOPED_TRACE("COOKIE_BUCKET");
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::COOKIE_BUCKET);
    SystemProfile expected;
    expected.set_cookie_bucket(profile_in.cookie_bucket());
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, profile_in, &actual);
    ExpectProfilesEqual(expected, actual);
  }
  {
    SCOPED_TRACE("EXPERIMENT_IDS");
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::EXPERIMENT_IDS);
    report.add_experiment_id(kExperimentId2);
    SystemProfile expected;
    expected.add_experiment_ids(kExperimentId2);
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, profile_in, &actual);
    ExpectProfilesEqual(expected, actual);
  }
}

TEST(SystemDataTest, FilteredSystemProfileAllFields) {
  const SystemProfile profile_in = MakeFullSystemProfile();
  ReportDefinition report;
  report.add_system_profile_field(SystemProfileField::OS);
  report.add_system_profile_field(SystemProfileField::ARCH);
  report.add_system_profile_field(SystemProfileField::BOARD_NAME);
  report.add_system_profile_field(SystemProfileField::PRODUCT_NAME);
  report.add_system_profile_field(SystemProfileField::SYSTEM_VERSION);
  report.add_system_profile_field(SystemProfileField::APP_VERSION);
  report.add_system_profile_field(SystemProfileField::CHANNEL);
  report.add_system_profile_field(SystemProfileField::BUILD_TYPE);
  report.add_system_profile_field(SystemProfileField::EXPERIMENT_IDS);
  report.add_system_profile_field(SystemProfileField::COOKIE_BUCKET);
  report.add_experiment_id(kExperimentId1);
  report.add_experiment_id(kExperimentId3);
  report.add_experiment_id(kUnusedExperimentId);

  SystemProfile expected = profile_in;
  expected.clear_experiment_ids();
  expected.add_experiment_ids(kExperimentId1);
  expected.add_experiment_ids(kExperimentId3);

  SystemProfile actual;
  SystemData::FilteredSystemProfile(report, profile_in, &actual);
  ExpectProfilesEqual(expected, actual);
}

TEST(SystemDataTest, FilteredSystemProfileExperimentIdsEdgeCases) {
  const SystemProfile profile_in = MakeFullSystemProfile();

  {
    SCOPED_TRACE("No report experiment_id configured");
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::EXPERIMENT_IDS);
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, profile_in, &actual);
    ExpectProfilesEqual(SystemProfile(), actual);
  }

  {
    SCOPED_TRACE("Empty profile_in experiment_ids");
    SystemProfile empty_experiments = profile_in;
    empty_experiments.clear_experiment_ids();
    ReportDefinition report;
    report.add_system_profile_field(SystemProfileField::EXPERIMENT_IDS);
    report.add_experiment_id(kExperimentId1);
    SystemProfile actual;
    SystemData::FilteredSystemProfile(report, empty_experiments, &actual);
    ExpectProfilesEqual(SystemProfile(), actual);
  }
}

TEST(SystemDataTest, FilteredSystemProfileUnknownFieldIgnored) {
  const SystemProfile profile_in = MakeFullSystemProfile();
  ReportDefinition report;
  report.add_system_profile_field(SystemProfileField::OS);
  report.add_system_profile_field(static_cast<SystemProfileField>(kUnknownSystemProfileField));

  SystemProfile expected;
  expected.set_os(profile_in.os());

  SystemProfile actual;
  SystemData::FilteredSystemProfile(report, profile_in, &actual);
  ExpectProfilesEqual(expected, actual);
}

}  // namespace cobalt::system_data
