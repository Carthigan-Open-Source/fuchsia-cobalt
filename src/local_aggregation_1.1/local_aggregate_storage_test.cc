// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1.1/local_aggregate_storage.h"

#include <memory>

#include "absl/strings/escaping.h"
#include "absl/strings/str_cat.h"
#include "src/lib/util/testing/test_with_files.h"
#include "src/local_aggregation_1.1/testing/test_registry.cb.h"
#include "src/logger/project_context_factory.h"
#include "src/logging.h"
#include "src/registry/cobalt_registry.pb.h"
#include "third_party/googletest/googlemock/include/gmock/gmock.h"
#include "third_party/googletest/googletest/include/gtest/gtest.h"

namespace cobalt::local_aggregation {
using ::testing::Contains;
using ::testing::Not;

namespace {

std::unique_ptr<CobaltRegistry> GetRegistry() {
  std::string bytes;
  if (!absl::Base64Unescape(kCobaltRegistryBase64, &bytes)) {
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

class LocalAggregateStorageTest : public util::testing::TestWithFiles {
 private:
  void SetUp() override {
    MakeTestFolder();
    ReplaceRegistry();
  }

 public:
  void ReplaceRegistry(std::unique_ptr<CobaltRegistry> registry = GetRegistry()) {
    global_project_context_factory_ =
        std::make_unique<logger::ProjectContextFactory>(std::move(registry));
    storage_ = std::make_unique<LocalAggregateStorage>(test_folder(), fs(),
                                                       global_project_context_factory_.get());
  }

 protected:
  std::unique_ptr<logger::ProjectContextFactory> global_project_context_factory_;
  std::unique_ptr<LocalAggregateStorage> storage_;
};

TEST_F(LocalAggregateStorageTest, MakesExpectedFiles) {
  // Root directory should contain expected customer_id: 123
  ASSERT_THAT(fs()->ListFiles(test_folder()).ConsumeValueOrDie(), Contains("123"));

  // Customer 123 directory should contain expected project: 1
  ASSERT_THAT(fs()->ListFiles(absl::StrCat(test_folder(), "/123")).ConsumeValueOrDie(),
              Contains("1"));

  // Customer 123 Project 1 directory should *not* contain the metric file: 1
  ASSERT_THAT(fs()->ListFiles(absl::StrCat(test_folder(), "/123/1")).ConsumeValueOrDie(),
              Not(Contains("1")));

  storage_->SaveMetricAggregate(123, 1, 1);

  // Customer 123 Project 1 directory should contain the metric file: 1
  ASSERT_THAT(fs()->ListFiles(absl::StrCat(test_folder(), "/123/1")).ConsumeValueOrDie(),
              Contains("1"));
}

TEST_F(LocalAggregateStorageTest, CanReadAlreadyWrittenFiles) {
  auto* agg = storage_->GetMetricAggregate(123, 1, 1);
  ASSERT_NE(agg, nullptr);
  agg->set_version(100);
  ASSERT_TRUE(storage_->SaveMetricAggregate(123, 1, 1).ok());

  ReplaceRegistry();
  ASSERT_NE(storage_->GetMetricAggregate(123, 1, 1), nullptr);
  ASSERT_TRUE(storage_->SaveMetricAggregate(123, 1, 1).ok());
}

TEST_F(LocalAggregateStorageTest, CleansUpOldMetrics) {
  storage_->SaveMetricAggregate(123, 1, 1);

  ASSERT_THAT(fs()->ListFiles(absl::StrCat(test_folder(), "/123/1")).ConsumeValueOrDie(),
              Contains("1"));

  auto registry = GetRegistry();
  google::protobuf::RepeatedPtrField<MetricDefinition>* metrics =
      registry->mutable_customers(0)->mutable_projects(0)->mutable_metrics();
  metrics->erase(metrics->begin() + kOccurrenceMetricMetricIndex);
  ReplaceRegistry(std::move(registry));

  ASSERT_THAT(fs()->ListFiles(absl::StrCat(test_folder(), "/123/1")).ConsumeValueOrDie(),
              Not(Contains("1")));
}

TEST_F(LocalAggregateStorageTest, CleansUpOldProjects) {
  storage_->SaveMetricAggregate(123, 1, 1);

  ASSERT_THAT(fs()->ListFiles(absl::StrCat(test_folder(), "/123")).ConsumeValueOrDie(),
              Contains("1"));
  ASSERT_THAT(fs()->ListFiles(absl::StrCat(test_folder(), "/123/1")).ConsumeValueOrDie(),
              Contains("1"));

  auto registry = GetRegistry();
  registry->mutable_customers(0)->mutable_projects()->RemoveLast();
  ReplaceRegistry(std::move(registry));

  ASSERT_THAT(fs()->ListFiles(absl::StrCat(test_folder(), "/123")).ConsumeValueOrDie(),
              Not(Contains("1")));
}

class LocalAggregateStorageMissingDirectoryTest : public util::testing::TestWithFiles {
 private:
  void SetUp() override {
    MakeTestFolder();
    ReplaceRegistry();
  }

 public:
  void ReplaceRegistry(std::unique_ptr<CobaltRegistry> registry = GetRegistry()) {
    global_project_context_factory_ =
        std::make_unique<logger::ProjectContextFactory>(std::move(registry));
    storage_ = std::make_unique<LocalAggregateStorage>(test_subfolder(), fs(),
                                                       global_project_context_factory_.get());
  }

 protected:
  std::string test_subfolder() { return absl::StrCat(test_folder(), "/sub"); }

  std::unique_ptr<logger::ProjectContextFactory> global_project_context_factory_;
  std::unique_ptr<LocalAggregateStorage> storage_;
};

TEST_F(LocalAggregateStorageMissingDirectoryTest, DontAssumeDirectoryExists) {
  // Root directory should contain expected customer_id: 123
  ASSERT_THAT(fs()->ListFiles(test_subfolder()).ConsumeValueOrDie(), Contains("123"));

  // Customer 123 directory should contain expected project: 1
  ASSERT_THAT(fs()->ListFiles(absl::StrCat(test_subfolder(), "/123")).ConsumeValueOrDie(),
              Contains("1"));

  // Customer 123 Project 1 directory should *not* contain the metric file: 1
  ASSERT_THAT(fs()->ListFiles(absl::StrCat(test_subfolder(), "/123/1")).ConsumeValueOrDie(),
              Not(Contains("1")));

  storage_->SaveMetricAggregate(123, 1, 1);

  // Customer 123 Project 1 directory should contain the metric file: 1
  ASSERT_THAT(fs()->ListFiles(absl::StrCat(test_subfolder(), "/123/1")).ConsumeValueOrDie(),
              Contains("1"));
}

}  // namespace cobalt::local_aggregation
