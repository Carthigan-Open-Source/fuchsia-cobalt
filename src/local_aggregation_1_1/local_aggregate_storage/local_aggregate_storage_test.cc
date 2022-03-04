// Copyright 2022 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.
#include "src/local_aggregation_1_1/local_aggregate_storage/local_aggregate_storage.h"

#include <gtest/gtest.h>

#include "absl/strings/escaping.h"
#include "src/lib/util/clock.h"
#include "src/lib/util/testing/test_with_files.h"
#include "src/local_aggregation_1_1/testing/test_registry.cb.h"
#include "src/logging.h"
#include "src/system_data/fake_system_data.h"

namespace cobalt::local_aggregation {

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
  void ReplaceRegistry(std::unique_ptr<CobaltRegistry> registry = GetRegistry(),
                       int64_t per_project_reserved_bytes = 0) {
    global_project_context_factory_ =
        std::make_unique<logger::ProjectContextFactory>(std::move(registry));
    storage_ = LocalAggregateStorage::New(
        LocalAggregateStorage::StorageStrategy::Immediate, test_folder(), fs(),
        global_project_context_factory_.get(), per_project_reserved_bytes);
  }

 protected:
  std::unique_ptr<logger::ProjectContextFactory> global_project_context_factory_;
  std::unique_ptr<LocalAggregateStorage> storage_;
};

TEST_F(LocalAggregateStorageTest, HandlesBookkeepingAsExpected) {
  auto proj = std::make_tuple(123, 100);

  // Passing a positive size_increase works as expected
  storage_->UpdateProjectSizeBy(proj, 10);
  EXPECT_EQ(storage_->AmountStored(proj), 10);
  // Passing a negative size_increase works as expected
  storage_->UpdateProjectSizeBy(proj, -5);
  EXPECT_EQ(storage_->AmountStored(proj), 5);
  // If the size increase is too large and would take the value negative, it should be clamped to 0.
  storage_->UpdateProjectSizeBy(proj, -8);
  EXPECT_EQ(storage_->AmountStored(proj), 0);
}
}  // namespace cobalt::local_aggregation
