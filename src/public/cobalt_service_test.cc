// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/public/cobalt_service.h"

#include <atomic>
#include <chrono>
#include <memory>
#include <sstream>
#include <string>
#include <utility>
#include <vector>

#include <gmock/gmock.h>
#include <gtest/gtest.h>

#include "absl/strings/escaping.h"
#include "src/lib/util/posix_file_system.h"
#include "src/observation_store/observation_store.h"
#include "src/uploader/shipping_manager.h"

namespace cobalt {

using uploader::ClearcutV1ShippingManager;
using uploader::ShippingManager;

namespace {

std::string MakeUniqueTestDirectoryName(const std::string& prefix) {
  static std::atomic<uint64_t> counter{0};
  std::stringstream dir_name;
  dir_name << prefix << "_"
           << std::chrono::duration_cast<std::chrono::milliseconds>(
                  std::chrono::system_clock::now().time_since_epoch())
                  .count()
           << "_" << counter.fetch_add(1);
  return dir_name.str();
}

struct ScopedCleanup {
  util::PosixFileSystem& fs;
  const std::string& dir;
  ~ScopedCleanup() { fs.DeleteRecursive(dir); }
};

// PosixFileSystem wrapper that fails MakeDirectory for a configured target path.
class FailingMakeDirectoryFileSystem : public util::PosixFileSystem {
 public:
  explicit FailingMakeDirectoryFileSystem(std::string failing_directory)
      : failing_directory_(std::move(failing_directory)) {}

  bool MakeDirectory(const std::string& directory) override {
    if (directory == failing_directory_) {
      ++failed_make_directory_calls_;
      return false;
    }
    return util::PosixFileSystem::MakeDirectory(directory);
  }

  [[nodiscard]] int failed_make_directory_calls() const { return failed_make_directory_calls_; }

 private:
  std::string failing_directory_;
  int failed_make_directory_calls_ = 0;
};

CobaltConfig MinConfigForTesting() {
  CobaltConfig cfg = {.client_secret = system_data::ClientSecret::GenerateNewSecret()};

  cfg.file_system = std::make_unique<util::PosixFileSystem>();
  cfg.target_pipeline = std::make_unique<LocalPipeline>();

  cfg.observation_store_directory = "/tmp/a";
  cfg.local_aggregate_store_dir = "/tmp/d";
  cfg.system_data_cache_path = "/tmp/e";

  return cfg;
}

std::unique_ptr<TargetPipeline> MinClearcutTargetPipeline() {
  return std::make_unique<TargetPipeline>(system_data::Environment::DEVEL,
                                          /*shuffler_encryption_key=*/"",
                                          /*analyzer_encryption_key=*/"", /*http_client=*/nullptr);
}

}  // namespace

class CobaltServicePeer {
 public:
  static bool HasShippingManager(const CobaltService& service, ShippingManager::Impl impl) {
    return service.shipping_manager_->impl() == impl;
  }

  static bool HasRealInternalMetrics(const CobaltService& service) {
    if (service.shipping_manager_->impl() == ShippingManager::Impl::CLEARCUTV1) {
      const uploader::ClearcutV1ShippingManager* clearcut_shipping =
          static_cast<const ClearcutV1ShippingManager*>(service.shipping_manager_.get());
      if (!clearcut_shipping->internal_metrics()->IsRealImpl()) {
        return false;
      }
      if (!clearcut_shipping->clearcut_uploader()->internal_metrics()->IsRealImpl()) {
        return false;
      }
    }

    return service.observation_store_->internal_metrics()->IsRealImpl();
  }

  static bool HasCivilTimeConverterInterface(const CobaltService& service) {
    return service.civil_time_converter_.get() != nullptr;
  }

  static bool HasObservationEncrypter(const CobaltService& service) {
    return service.observation_writer_.observation_encrypter() != nullptr;
  }

  static const util::EncryptedMessageMaker* encrypt_to_analyzer(const CobaltService& service) {
    return service.encrypt_to_analyzer_.get();
  }

  static const util::EncryptedMessageMaker* encrypt_to_shuffler(const CobaltService& service) {
    return service.encrypt_to_shuffler_.get();
  }

  static observation_store::ObservationStore& observation_store(CobaltService& service) {
    return service.observation_store();
  }
};

TEST(CobaltService, FailsConstructionWithNoGlobalRegistry) {
  CobaltConfig cfg = MinConfigForTesting();
  cfg.global_registry = nullptr;
  lib::statusor::StatusOr<std::unique_ptr<CobaltService>> service =
      CobaltService::Create(std::move(cfg));
  ASSERT_EQ(service.status().error_code(), StatusCode::INVALID_ARGUMENT);
  ASSERT_THAT(service.status().error_message(),
              testing::HasSubstr("CobaltService requires a non-null global_registry"));
}

TEST(CobaltService, DoesNotCreateInternalLoggerWithEmptyGlobalRegistry) {
  CobaltConfig cfg = MinConfigForTesting();
  cfg.global_registry = std::make_unique<CobaltRegistry>();
  std::unique_ptr<CobaltService> service = CobaltService::Create(std::move(cfg)).value();
  EXPECT_FALSE(service->has_internal_logger());
  EXPECT_TRUE(CobaltServicePeer::HasShippingManager(*service, ShippingManager::Impl::OTHER));
  EXPECT_FALSE(CobaltServicePeer::HasRealInternalMetrics(*service));
}

TEST(CobaltService, CreatesInternalLoggerWithValidRegistry) {
  CobaltConfig cfg = MinConfigForTesting();
  cfg.global_registry = std::make_unique<CobaltRegistry>();
  std::string registry_bytes;
  ASSERT_TRUE(absl::Base64Unescape(cobalt::logger::kConfig, &registry_bytes));
  ASSERT_TRUE(cfg.global_registry->ParseFromString(registry_bytes));
  std::unique_ptr<CobaltService> service = CobaltService::Create(std::move(cfg)).value();
  EXPECT_TRUE(service->has_internal_logger());
  EXPECT_TRUE(CobaltServicePeer::HasShippingManager(*service, ShippingManager::Impl::OTHER));
  EXPECT_TRUE(CobaltServicePeer::HasRealInternalMetrics(*service));
}

// Tests that when a real ClearcutV1ShippingManager is used that it
// gets a real internal logger to use.
TEST(CobaltService, CreatesClearcutV1ShippingManager) {
  CobaltConfig cfg = MinConfigForTesting();
  cfg.global_registry = std::make_unique<CobaltRegistry>();
  cfg.target_pipeline = MinClearcutTargetPipeline();
  std::string registry_bytes;
  ASSERT_TRUE(absl::Base64Unescape(cobalt::logger::kConfig, &registry_bytes));
  ASSERT_TRUE(cfg.global_registry->ParseFromString(registry_bytes));
  std::unique_ptr<CobaltService> service = CobaltService::Create(std::move(cfg)).value();
  EXPECT_TRUE(service->has_internal_logger());
  ASSERT_TRUE(CobaltServicePeer::HasShippingManager(*service, ShippingManager::Impl::CLEARCUTV1));
  EXPECT_TRUE(CobaltServicePeer::HasRealInternalMetrics(*service));
}

TEST(CobaltServiceTest, CreatesDefaultCivilTimeConverter) {
  CobaltConfig cfg = MinConfigForTesting();
  EXPECT_EQ(cfg.civil_time_converter, nullptr);
  cfg.global_registry = std::make_unique<CobaltRegistry>();
  std::unique_ptr<CobaltService> service = CobaltService::Create(std::move(cfg)).value();
  EXPECT_TRUE(CobaltServicePeer::HasCivilTimeConverterInterface(*service));
}

TEST(CobaltServiceTest, DeferObservationEncryptionDefaultsToTrueAndOmitsWriterEncrypter) {
  CobaltConfig cfg = MinConfigForTesting();
  EXPECT_TRUE(cfg.defer_observation_encryption);
  cfg.global_registry = std::make_unique<CobaltRegistry>();
  lib::statusor::StatusOr<std::unique_ptr<CobaltService>> service =
      CobaltService::Create(std::move(cfg));
  ASSERT_TRUE(service.ok());
  ASSERT_NE(*service, nullptr);
  EXPECT_FALSE(CobaltServicePeer::HasObservationEncrypter(**service));
}

TEST(CobaltServiceTest, DeferObservationEncryptionFalseConfiguresWriterEncrypter) {
  CobaltConfig cfg = MinConfigForTesting();
  cfg.defer_observation_encryption = false;
  cfg.global_registry = std::make_unique<CobaltRegistry>();
  lib::statusor::StatusOr<std::unique_ptr<CobaltService>> service =
      CobaltService::Create(std::move(cfg));
  ASSERT_TRUE(service.ok());
  ASSERT_NE(*service, nullptr);
  EXPECT_TRUE(CobaltServicePeer::HasObservationEncrypter(**service));
}

TEST(CobaltServiceTest, CustomEncryptedMessageMakersTakePrecedenceOverStaticKeys) {
  CobaltConfig cfg = MinConfigForTesting();
  cfg.global_registry = std::make_unique<CobaltRegistry>();

  cfg.target_pipeline = std::make_unique<TargetPipeline>(
      system_data::Environment::DEVEL, /*shuffler_encryption_key=*/"invalid-static-shuffler-key",
      /*analyzer_encryption_key=*/"invalid-static-analyzer-key", /*http_client=*/nullptr);
  auto custom_shuffler = std::make_unique<util::UnencryptedMessageMaker>();
  const util::EncryptedMessageMaker* expected_shuffler = custom_shuffler.get();
  auto custom_analyzer = std::make_unique<util::UnencryptedMessageMaker>();
  const util::EncryptedMessageMaker* expected_analyzer = custom_analyzer.get();
  cfg.target_pipeline->SetShufflerEncryptedMessageMaker(std::move(custom_shuffler));
  cfg.target_pipeline->SetAnalyzerEncryptedMessageMaker(std::move(custom_analyzer));

  lib::statusor::StatusOr<std::unique_ptr<CobaltService>> service =
      CobaltService::Create(std::move(cfg));
  ASSERT_TRUE(service.ok());
  ASSERT_NE(*service, nullptr);
  EXPECT_EQ(CobaltServicePeer::encrypt_to_shuffler(**service), expected_shuffler);
  EXPECT_EQ(CobaltServicePeer::encrypt_to_analyzer(**service), expected_analyzer);
}

TEST(CobaltServiceTest, CreatesObservationStoreDirectoryAndUsesFileObservationStore) {
  util::PosixFileSystem cleanup_fs;
  const std::string test_dir = MakeUniqueTestDirectoryName("/tmp/cobalt_service_obs_store_test");
  ASSERT_TRUE(cleanup_fs.MakeDirectory(test_dir));
  ScopedCleanup cleanup{.fs = cleanup_fs, .dir = test_dir};

  const std::string obs_store_dir = test_dir + "/obs_store";
  ASSERT_FALSE(cleanup_fs.ListFiles(obs_store_dir).ok());

  CobaltConfig cfg = MinConfigForTesting();
  cfg.global_registry = std::make_unique<CobaltRegistry>();
  cfg.max_bytes_per_event = 100;
  cfg.max_bytes_per_envelope = 400;
  cfg.max_bytes_total = 10000;
  cfg.observation_store_directory = obs_store_dir;
  cfg.local_aggregate_store_dir = test_dir + "/local_agg";
  cfg.system_data_cache_path = test_dir + "/sys_data";
  cfg.start_worker_threads = false;

  lib::statusor::StatusOr<std::unique_ptr<CobaltService>> service =
      CobaltService::Create(std::move(cfg));
  ASSERT_TRUE(service.ok());
  ASSERT_NE(*service, nullptr);
  EXPECT_TRUE(cleanup_fs.ListFiles(obs_store_dir).ok());

  auto message = std::make_unique<EncryptedMessage>();
  message->set_ciphertext("test_observation");
  auto metadata = std::make_unique<ObservationMetadata>();
  metadata->set_customer_id(1);
  metadata->set_project_id(1);
  metadata->set_metric_id(1);

  ASSERT_EQ(CobaltServicePeer::observation_store(**service)
                .StoreObservation(std::move(message), std::move(metadata),
                                  /*is_contribution=*/false)
                .error_code(),
            StatusCode::OK);
  const lib::statusor::StatusOr<std::vector<std::string>> files =
      cleanup_fs.ListFiles(obs_store_dir);
  ASSERT_TRUE(files.ok());
  EXPECT_FALSE(files.value().empty());
}

TEST(CobaltServiceTest, UsesExistingObservationStoreDirectoryAcrossRestart) {
  util::PosixFileSystem cleanup_fs;
  const std::string test_dir = MakeUniqueTestDirectoryName("/tmp/cobalt_service_obs_restart_test");
  ASSERT_TRUE(cleanup_fs.MakeDirectory(test_dir));
  ScopedCleanup cleanup{.fs = cleanup_fs, .dir = test_dir};

  const std::string obs_store_dir = test_dir + "/obs_store";
  {
    CobaltConfig first_cfg = MinConfigForTesting();
    first_cfg.global_registry = std::make_unique<CobaltRegistry>();
    first_cfg.max_bytes_per_event = 100;
    first_cfg.max_bytes_per_envelope = 400;
    first_cfg.max_bytes_total = 10000;
    first_cfg.observation_store_directory = obs_store_dir;
    first_cfg.local_aggregate_store_dir = test_dir + "/local_agg";
    first_cfg.system_data_cache_path = test_dir + "/sys_data";
    first_cfg.start_worker_threads = false;

    lib::statusor::StatusOr<std::unique_ptr<CobaltService>> first_service =
        CobaltService::Create(std::move(first_cfg));
    ASSERT_TRUE(first_service.ok());
    ASSERT_NE(*first_service, nullptr);

    auto message = std::make_unique<EncryptedMessage>();
    message->set_ciphertext("persisted_across_restart");
    auto metadata = std::make_unique<ObservationMetadata>();
    metadata->set_customer_id(1);
    metadata->set_project_id(1);
    metadata->set_metric_id(1);

    ASSERT_EQ(CobaltServicePeer::observation_store(**first_service)
                  .StoreObservation(std::move(message), std::move(metadata),
                                    /*is_contribution=*/false)
                  .error_code(),
              StatusCode::OK);
  }
  ASSERT_TRUE(cleanup_fs.ListFiles(obs_store_dir).ok());

  auto failing_fs = std::make_unique<FailingMakeDirectoryFileSystem>(obs_store_dir);
  const FailingMakeDirectoryFileSystem* failing_fs_ptr = failing_fs.get();

  CobaltConfig second_cfg = MinConfigForTesting();
  second_cfg.file_system = std::move(failing_fs);
  second_cfg.global_registry = std::make_unique<CobaltRegistry>();
  second_cfg.max_bytes_per_event = 100;
  second_cfg.max_bytes_per_envelope = 400;
  second_cfg.max_bytes_total = 10000;
  second_cfg.observation_store_directory = obs_store_dir;
  second_cfg.local_aggregate_store_dir = test_dir + "/local_agg";
  second_cfg.system_data_cache_path = test_dir + "/sys_data";
  second_cfg.start_worker_threads = false;

  lib::statusor::StatusOr<std::unique_ptr<CobaltService>> second_service =
      CobaltService::Create(std::move(second_cfg));
  ASSERT_TRUE(second_service.ok());
  ASSERT_NE(*second_service, nullptr);
  EXPECT_EQ(failing_fs_ptr->failed_make_directory_calls(), 0);

  observation_store::ObservationStore& store =
      CobaltServicePeer::observation_store(**second_service);
  EXPECT_FALSE(store.Empty());
  std::unique_ptr<observation_store::ObservationStore::EnvelopeHolder> holder =
      store.TakeNextEnvelopeHolder();
  ASSERT_NE(holder, nullptr);
  util::PinnedUniquePtr<util::EncryptedMessageMaker> encrypter =
      util::EncryptedMessageMaker::MakeUnencrypted();
  const Envelope& envelope = holder->GetEnvelope(encrypter.get());
  ASSERT_EQ(envelope.batch_size(), 1);
  ASSERT_EQ(envelope.batch(0).encrypted_observation_size(), 1);
  EXPECT_EQ(envelope.batch(0).encrypted_observation(0).ciphertext(), "persisted_across_restart");
}

TEST(CobaltServiceTest, FallsBackToMemoryObservationStoreWhenMakeDirectoryFails) {
  util::PosixFileSystem cleanup_fs;
  const std::string test_dir = MakeUniqueTestDirectoryName("/tmp/cobalt_service_obs_fallback_test");
  ASSERT_TRUE(cleanup_fs.MakeDirectory(test_dir));
  ScopedCleanup cleanup{.fs = cleanup_fs, .dir = test_dir};

  const std::string obs_store_dir = test_dir + "/uncreatable_obs_store";
  auto failing_fs = std::make_unique<FailingMakeDirectoryFileSystem>(obs_store_dir);
  const FailingMakeDirectoryFileSystem* failing_fs_ptr = failing_fs.get();

  CobaltConfig cfg = MinConfigForTesting();
  cfg.file_system = std::move(failing_fs);
  cfg.global_registry = std::make_unique<CobaltRegistry>();
  cfg.max_bytes_per_event = 100;
  cfg.max_bytes_per_envelope = 400;
  cfg.max_bytes_total = 10000;
  cfg.observation_store_directory = obs_store_dir;
  cfg.local_aggregate_store_dir = test_dir + "/local_agg";
  cfg.system_data_cache_path = test_dir + "/sys_data";
  cfg.start_worker_threads = false;

  lib::statusor::StatusOr<std::unique_ptr<CobaltService>> service =
      CobaltService::Create(std::move(cfg));
  ASSERT_TRUE(service.ok());
  ASSERT_NE(*service, nullptr);
  EXPECT_EQ(failing_fs_ptr->failed_make_directory_calls(), 1);
  EXPECT_FALSE(cleanup_fs.ListFiles(obs_store_dir).ok());

  observation_store::ObservationStore& store = CobaltServicePeer::observation_store(**service);
  auto message = std::make_unique<EncryptedMessage>();
  message->set_ciphertext("in_memory_observation");
  auto metadata = std::make_unique<ObservationMetadata>();
  metadata->set_customer_id(1);
  metadata->set_project_id(1);
  metadata->set_metric_id(1);

  ASSERT_EQ(store
                .StoreObservation(std::move(message), std::move(metadata),
                                  /*is_contribution=*/false)
                .error_code(),
            StatusCode::OK);
  EXPECT_FALSE(store.Empty());
  EXPECT_EQ((*service)->num_observations_added(), 1u);

  std::unique_ptr<observation_store::ObservationStore::EnvelopeHolder> holder =
      store.TakeNextEnvelopeHolder();
  ASSERT_NE(holder, nullptr);
  util::PinnedUniquePtr<util::EncryptedMessageMaker> encrypter =
      util::EncryptedMessageMaker::MakeUnencrypted();
  const Envelope& envelope = holder->GetEnvelope(encrypter.get());
  ASSERT_EQ(envelope.batch_size(), 1);
  ASSERT_EQ(envelope.batch(0).encrypted_observation_size(), 1);
  EXPECT_EQ(envelope.batch(0).encrypted_observation(0).ciphertext(), "in_memory_observation");
  EXPECT_FALSE(cleanup_fs.FileExists(obs_store_dir));
}

}  // namespace cobalt
