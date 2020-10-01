// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/pb/metadata_builder.h"

#include <chrono>

#include <gtest/gtest.h>

#include "absl/strings/str_cat.h"
#include "src/lib/util/clock.h"
#include "src/lib/util/datetime_util.h"
#include "src/lib/util/posix_file_system.h"
#include "src/lib/util/testing/test_with_files.h"
#include "src/logger/project_context.h"
#include "src/logging.h"
#include "src/registry/metric_definition.pb.h"
#include "src/registry/report_definition.pb.h"
#include "src/system_data/fake_system_data.h"

namespace cobalt {

class MetadataBuilderTest : public util::testing::TestWithFiles {};

TEST_F(MetadataBuilderTest, FiltersAsExpected) {
  util::PosixFileSystem fs;
  system_data::FakeSystemData system_data;
  MetadataBuilder builder(&system_data, system_data_cache_path(), &fs);

  const auto kCustomerId = 12;
  const auto kProjectId = 34;
  const auto kMetricId = 56;
  const auto kReportId = 78;

  Project proj;
  proj.set_customer_id(kCustomerId);
  proj.set_project_id(kProjectId);

  MetricDefinition metric;
  metric.set_id(kMetricId);
  metric.set_time_zone_policy(MetricDefinition::UTC);

  ReportDefinition report;
  report.set_id(kReportId);
  report.add_system_profile_field(SystemProfileField::BOARD_NAME);
  report.add_system_profile_field(SystemProfileField::PRODUCT_NAME);
  report.add_system_profile_field(SystemProfileField::CHANNEL);

  logger::MetricRef metric_ref(&proj, &metric);
  auto metadata = builder.Build(metric_ref, report, 0);
  ASSERT_EQ(metadata->customer_id(), kCustomerId);
  ASSERT_EQ(metadata->project_id(), kProjectId);
  ASSERT_EQ(metadata->metric_id(), kMetricId);
  ASSERT_EQ(metadata->report_id(), kReportId);

  // These fields should match, since they were selcted.
  ASSERT_EQ(metadata->system_profile().board_name(), system_data.system_profile().board_name());
  ASSERT_EQ(metadata->system_profile().product_name(), system_data.system_profile().product_name());
  ASSERT_EQ(metadata->system_profile().channel(), system_data.channel());

  // These fields should not match.
  ASSERT_NE(metadata->system_profile().os(), system_data.system_profile().os());
  ASSERT_NE(metadata->system_profile().arch(), system_data.system_profile().arch());
  ASSERT_NE(metadata->system_profile().realm(), system_data.system_profile().realm());
}

}  // namespace cobalt
