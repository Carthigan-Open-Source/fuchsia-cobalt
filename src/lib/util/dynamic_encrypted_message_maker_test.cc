// Copyright 2026 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/lib/util/dynamic_encrypted_message_maker.h"

#include <atomic>
#include <chrono>
#include <cstdint>
#include <memory>
#include <string>
#include <thread>
#include <utility>
#include <vector>

#include <gtest/gtest.h>

#include "proto/tink.pb.h"
#include "src/lib/util/datetime_util.h"
#include "src/lib/util/hybrid_tink_encrypted_message_maker.h"
#include "src/pb/cobalt_public_keys.pb.h"
#include "src/pb/encrypted_message.pb.h"
#include "src/pb/envelope.pb.h"
#include "src/pb/observation.pb.h"
#include "src/public/lib/clock_interfaces.h"
#include "tink/cleartext_keyset_handle.h"
#include "tink/hybrid/config_v0.h"
#include "tink/hybrid_config.h"
#include "tink/hybrid_decrypt.h"
#include "tink/hybrid_key_templates.h"
#include "tink/insecure_secret_key_access.h"
#include "tink/keyset_handle.h"

namespace cobalt::util {
namespace {

constexpr uint32_t kProdShufflerKeyIndex = 10;
constexpr uint32_t kProdAnalyzerKeyIndex = 11;
constexpr uint32_t kDevShufflerKeyIndex = 20;
constexpr uint32_t kDevAnalyzerKeyIndex = 21;
constexpr int64_t kDefaultExpirationSecs = 2000;
constexpr int64_t kDevExpirationOffsetSecs = 500;
constexpr int64_t kInitialTimeSecs = 1000;
constexpr int64_t kBeforeExpirationSecs = 1999;
constexpr int64_t kAfterExpirationSecs = 2001;
constexpr int64_t kLongExpirationSecs = 5000;
constexpr uint32_t kTestMetricId = 42;
constexpr uint32_t kInitialKeyIndex = 1;
constexpr uint32_t kFirstUpdatedKeyIndex = 2;
constexpr uint32_t kMaxConcurrentKeyIndex = 100;
constexpr int kNumReaderThreads = 4;

class FakeSystemClock : public SystemClockInterface {
 public:
  explicit FakeSystemClock(int64_t now_secs) : now_secs_(now_secs) {}

  std::chrono::system_clock::time_point now() override { return FromUnixSeconds(now_secs_.load()); }

  void SetNowSecs(int64_t now_secs) { now_secs_.store(now_secs); }

 private:
  std::atomic<int64_t> now_secs_;
};

class DynamicEncryptedMessageMakerTest : public ::testing::Test {
 protected:
  void SetUp() override {
    auto status = ::crypto::tink::HybridConfig::Register();
    ASSERT_TRUE(status.ok());

    auto keyset_a = ::crypto::tink::KeysetHandle::GenerateNew(
        ::crypto::tink::HybridKeyTemplates::EciesP256HkdfHmacSha256Aes128Gcm());
    ASSERT_TRUE(keyset_a.ok());
    keyset_handle_a_ = *std::move(keyset_a);

    auto public_handle_a = keyset_handle_a_->GetPublicKeysetHandle();
    ASSERT_TRUE(public_handle_a.ok());
    auto public_keyset_a = ::crypto::tink::CleartextKeysetHandle::GetKeysetOrError(
        **public_handle_a, ::crypto::tink::InsecureSecretKeyAccess::Get());
    ASSERT_TRUE(public_keyset_a.ok());
    ASSERT_TRUE(public_keyset_a.value().SerializeToString(&public_keyset_bytes_a_));

    auto keyset_b = ::crypto::tink::KeysetHandle::GenerateNew(
        ::crypto::tink::HybridKeyTemplates::EciesP256HkdfHmacSha256Aes128Gcm());
    ASSERT_TRUE(keyset_b.ok());
    keyset_handle_b_ = *std::move(keyset_b);

    auto public_handle_b = keyset_handle_b_->GetPublicKeysetHandle();
    ASSERT_TRUE(public_handle_b.ok());
    auto public_keyset_b = ::crypto::tink::CleartextKeysetHandle::GetKeysetOrError(
        **public_handle_b, ::crypto::tink::InsecureSecretKeyAccess::Get());
    ASSERT_TRUE(public_keyset_b.ok());
    ASSERT_TRUE(public_keyset_b.value().SerializeToString(&public_keyset_bytes_b_));
  }

  [[nodiscard]] const ::crypto::tink::KeysetHandle& keyset_handle_a() const {
    return *keyset_handle_a_;
  }

  [[nodiscard]] const ::crypto::tink::KeysetHandle& keyset_handle_b() const {
    return *keyset_handle_b_;
  }

  [[nodiscard]] static ::crypto::tink::util::StatusOr<std::string> DecryptWithHandle(
      const ::crypto::tink::KeysetHandle& handle, const std::string& ciphertext,
      const std::string& context_info) {
    auto decrypter =
        handle.GetPrimitive<::crypto::tink::HybridDecrypt>(::crypto::tink::ConfigHybridV0());
    if (!decrypter.ok()) {
      return decrypter.status();
    }
    return (*decrypter)->Decrypt(ciphertext, context_info);
  }

  [[nodiscard]] CobaltPublicKeys BuildValidPublicKeysProto(int64_t expiration_secs) const {
    CobaltPublicKeys keys;
    keys.mutable_prod_shuffler_key()->set_public_tink_keyset(public_keyset_bytes_a_);
    keys.mutable_prod_shuffler_key()->set_key_index(kProdShufflerKeyIndex);
    keys.mutable_prod_shuffler_key()->set_expiration_timestamp_secs(expiration_secs);

    keys.mutable_prod_analyzer_key()->set_public_tink_keyset(public_keyset_bytes_b_);
    keys.mutable_prod_analyzer_key()->set_key_index(kProdAnalyzerKeyIndex);
    keys.mutable_prod_analyzer_key()->set_expiration_timestamp_secs(expiration_secs);

    keys.mutable_dev_shuffler_key()->set_public_tink_keyset(public_keyset_bytes_b_);
    keys.mutable_dev_shuffler_key()->set_key_index(kDevShufflerKeyIndex);
    keys.mutable_dev_shuffler_key()->set_expiration_timestamp_secs(expiration_secs +
                                                                   kDevExpirationOffsetSecs);

    keys.mutable_dev_analyzer_key()->set_public_tink_keyset(public_keyset_bytes_a_);
    keys.mutable_dev_analyzer_key()->set_key_index(kDevAnalyzerKeyIndex);
    keys.mutable_dev_analyzer_key()->set_expiration_timestamp_secs(expiration_secs +
                                                                   kDevExpirationOffsetSecs);
    return keys;
  }

  [[nodiscard]] std::string BuildValidPublicKeysBytes(int64_t expiration_secs) const {
    return BuildValidPublicKeysProto(expiration_secs).SerializeAsString();
  }

 private:
  std::unique_ptr<::crypto::tink::KeysetHandle> keyset_handle_a_;
  std::unique_ptr<::crypto::tink::KeysetHandle> keyset_handle_b_;
  std::string public_keyset_bytes_a_;
  std::string public_keyset_bytes_b_;
};

TEST_F(DynamicEncryptedMessageMakerTest,
       ParsePublicKeysForProdEncryptsWithProdShufflerAndAnalyzerKeys) {
  const std::string pb_bytes = BuildValidPublicKeysBytes(kDefaultExpirationSecs);

  lib::statusor::StatusOr<ParsedKeyset> prod_result =
      ParsePublicKeys(pb_bytes, system_data::Environment::PROD);

  ASSERT_TRUE(prod_result.ok()) << prod_result.status().error_message();
  EXPECT_EQ(prod_result->shuffler_key().key_index(), kProdShufflerKeyIndex);
  EXPECT_EQ(prod_result->shuffler_key().expiration_timestamp_secs(), kDefaultExpirationSecs);
  EXPECT_EQ(prod_result->analyzer_key().key_index(), kProdAnalyzerKeyIndex);
  EXPECT_EQ(prod_result->analyzer_key().expiration_timestamp_secs(), kDefaultExpirationSecs);

  Observation obs;
  obs.set_random_id("prod-obs");
  EncryptedMessage encrypted_obs;
  PinnedUniquePtr<EncryptedMessageMaker> analyzer_maker(prod_result->TakeAnalyzerKey().TakeMaker());
  ASSERT_TRUE(analyzer_maker->Encrypt(obs, &encrypted_obs));
  EXPECT_EQ(encrypted_obs.key_index(), kProdAnalyzerKeyIndex);
  auto decrypted_obs_bytes =
      DecryptWithHandle(keyset_handle_b(), encrypted_obs.ciphertext(), kAnalyzerContextInfo);
  ASSERT_TRUE(decrypted_obs_bytes.ok());
  Observation decrypted_obs;
  ASSERT_TRUE(decrypted_obs.ParseFromString(*decrypted_obs_bytes));
  EXPECT_EQ(decrypted_obs.random_id(), "prod-obs");

  Envelope env_proto;
  env_proto.add_batch()->mutable_meta_data()->set_metric_id(kTestMetricId);
  EncryptedMessage encrypted_env;
  PinnedUniquePtr<EncryptedMessageMaker> shuffler_maker(prod_result->TakeShufflerKey().TakeMaker());
  ASSERT_TRUE(shuffler_maker->Encrypt(env_proto, &encrypted_env));
  EXPECT_EQ(encrypted_env.key_index(), kProdShufflerKeyIndex);
  auto decrypted_env_bytes =
      DecryptWithHandle(keyset_handle_a(), encrypted_env.ciphertext(), kShufflerContextInfo);
  ASSERT_TRUE(decrypted_env_bytes.ok());
  Envelope decrypted_env;
  ASSERT_TRUE(decrypted_env.ParseFromString(*decrypted_env_bytes));
  EXPECT_EQ(decrypted_env.batch(0).meta_data().metric_id(), kTestMetricId);
}

TEST_F(DynamicEncryptedMessageMakerTest,
       ParsePublicKeysForDevelEncryptsWithDevShufflerAndAnalyzerKeys) {
  const std::string pb_bytes = BuildValidPublicKeysBytes(kDefaultExpirationSecs);

  lib::statusor::StatusOr<ParsedKeyset> dev_result =
      ParsePublicKeys(pb_bytes, system_data::Environment::DEVEL);

  ASSERT_TRUE(dev_result.ok()) << dev_result.status().error_message();
  EXPECT_EQ(dev_result->shuffler_key().key_index(), kDevShufflerKeyIndex);
  EXPECT_EQ(dev_result->shuffler_key().expiration_timestamp_secs(),
            kDefaultExpirationSecs + kDevExpirationOffsetSecs);
  EXPECT_EQ(dev_result->analyzer_key().key_index(), kDevAnalyzerKeyIndex);
  EXPECT_EQ(dev_result->analyzer_key().expiration_timestamp_secs(),
            kDefaultExpirationSecs + kDevExpirationOffsetSecs);

  Observation obs;
  obs.set_random_id("dev-obs");
  EncryptedMessage encrypted_obs;
  PinnedUniquePtr<EncryptedMessageMaker> analyzer_maker(dev_result->TakeAnalyzerKey().TakeMaker());
  ASSERT_TRUE(analyzer_maker->Encrypt(obs, &encrypted_obs));
  EXPECT_EQ(encrypted_obs.key_index(), kDevAnalyzerKeyIndex);
  auto decrypted_obs_bytes =
      DecryptWithHandle(keyset_handle_a(), encrypted_obs.ciphertext(), kAnalyzerContextInfo);
  ASSERT_TRUE(decrypted_obs_bytes.ok());
  Observation decrypted_obs;
  ASSERT_TRUE(decrypted_obs.ParseFromString(*decrypted_obs_bytes));
  EXPECT_EQ(decrypted_obs.random_id(), "dev-obs");

  Envelope env_proto;
  env_proto.add_batch()->mutable_meta_data()->set_metric_id(kTestMetricId);
  EncryptedMessage encrypted_env;
  PinnedUniquePtr<EncryptedMessageMaker> shuffler_maker(dev_result->TakeShufflerKey().TakeMaker());
  ASSERT_TRUE(shuffler_maker->Encrypt(env_proto, &encrypted_env));
  EXPECT_EQ(encrypted_env.key_index(), kDevShufflerKeyIndex);
  auto decrypted_env_bytes =
      DecryptWithHandle(keyset_handle_b(), encrypted_env.ciphertext(), kShufflerContextInfo);
  ASSERT_TRUE(decrypted_env_bytes.ok());
  Envelope decrypted_env;
  ASSERT_TRUE(decrypted_env.ParseFromString(*decrypted_env_bytes));
  EXPECT_EQ(decrypted_env.batch(0).meta_data().metric_id(), kTestMetricId);
}

TEST_F(DynamicEncryptedMessageMakerTest, ParsePublicKeysOnlyValidatesSelectedEnvironmentKeys) {
  CobaltPublicKeys prod_only_keys = BuildValidPublicKeysProto(kDefaultExpirationSecs);
  prod_only_keys.clear_dev_shuffler_key();
  prod_only_keys.clear_dev_analyzer_key();

  lib::statusor::StatusOr<ParsedKeyset> result =
      ParsePublicKeys(prod_only_keys.SerializeAsString(), system_data::Environment::PROD);

  ASSERT_TRUE(result.ok()) << result.status();
  ParsedKeyset parsed = std::move(result).value();
  EXPECT_EQ(parsed.shuffler_key().key_index(), kProdShufflerKeyIndex);
  EXPECT_EQ(parsed.analyzer_key().key_index(), kProdAnalyzerKeyIndex);
}

TEST_F(DynamicEncryptedMessageMakerTest,
       ParsePublicKeysProdShufflerEarlierClampsBothKeysToShufflerExpiration) {
  CobaltPublicKeys keys = BuildValidPublicKeysProto(kLongExpirationSecs);
  keys.mutable_prod_shuffler_key()->set_expiration_timestamp_secs(kDefaultExpirationSecs);
  keys.mutable_prod_analyzer_key()->set_expiration_timestamp_secs(kLongExpirationSecs);

  lib::statusor::StatusOr<ParsedKeyset> result =
      ParsePublicKeys(keys.SerializeAsString(), system_data::Environment::PROD);

  ASSERT_TRUE(result.ok()) << result.status().error_message();
  EXPECT_EQ(result->shuffler_key().expiration_timestamp_secs(), kDefaultExpirationSecs);
  EXPECT_EQ(result->analyzer_key().expiration_timestamp_secs(), kDefaultExpirationSecs);
}

TEST_F(DynamicEncryptedMessageMakerTest,
       ParsePublicKeysProdAnalyzerEarlierClampsBothKeysToAnalyzerExpiration) {
  CobaltPublicKeys keys = BuildValidPublicKeysProto(kLongExpirationSecs);
  keys.mutable_prod_shuffler_key()->set_expiration_timestamp_secs(kLongExpirationSecs);
  keys.mutable_prod_analyzer_key()->set_expiration_timestamp_secs(kDefaultExpirationSecs);

  lib::statusor::StatusOr<ParsedKeyset> result =
      ParsePublicKeys(keys.SerializeAsString(), system_data::Environment::PROD);

  ASSERT_TRUE(result.ok()) << result.status().error_message();
  EXPECT_EQ(result->shuffler_key().expiration_timestamp_secs(), kDefaultExpirationSecs);
  EXPECT_EQ(result->analyzer_key().expiration_timestamp_secs(), kDefaultExpirationSecs);
}

TEST_F(DynamicEncryptedMessageMakerTest,
       ParsePublicKeysDevelAnalyzerEarlierClampsBothKeysToAnalyzerExpiration) {
  CobaltPublicKeys keys = BuildValidPublicKeysProto(kLongExpirationSecs);
  keys.mutable_dev_shuffler_key()->set_expiration_timestamp_secs(kLongExpirationSecs);
  keys.mutable_dev_analyzer_key()->set_expiration_timestamp_secs(kDefaultExpirationSecs);

  lib::statusor::StatusOr<ParsedKeyset> result =
      ParsePublicKeys(keys.SerializeAsString(), system_data::Environment::DEVEL);

  ASSERT_TRUE(result.ok()) << result.status().error_message();
  EXPECT_EQ(result->shuffler_key().expiration_timestamp_secs(), kDefaultExpirationSecs);
  EXPECT_EQ(result->analyzer_key().expiration_timestamp_secs(), kDefaultExpirationSecs);
}

TEST_F(DynamicEncryptedMessageMakerTest, ParsePublicKeysEmptyBytesReturnsInvalidArgument) {
  lib::statusor::StatusOr<ParsedKeyset> result =
      ParsePublicKeys("", system_data::Environment::PROD);

  ASSERT_FALSE(result.ok());
  EXPECT_EQ(result.status().error_code(), StatusCode::INVALID_ARGUMENT);
}

TEST_F(DynamicEncryptedMessageMakerTest, ParsePublicKeysCorruptProtoReturnsInvalidArgument) {
  lib::statusor::StatusOr<ParsedKeyset> result =
      ParsePublicKeys("corrupt-proto-bytes", system_data::Environment::PROD);

  ASSERT_FALSE(result.ok());
  EXPECT_EQ(result.status().error_code(), StatusCode::INVALID_ARGUMENT);
}

TEST_F(DynamicEncryptedMessageMakerTest,
       ParsePublicKeysUnsupportedEnvironmentReturnsInvalidArgument) {
  lib::statusor::StatusOr<ParsedKeyset> result = ParsePublicKeys(
      BuildValidPublicKeysBytes(kDefaultExpirationSecs), system_data::Environment::LOCAL);

  ASSERT_FALSE(result.ok());
  EXPECT_EQ(result.status().error_code(), StatusCode::INVALID_ARGUMENT);
}

TEST_F(DynamicEncryptedMessageMakerTest, ParsePublicKeysZeroKeyIndexReturnsInvalidArgument) {
  CobaltPublicKeys zero_index_keys = BuildValidPublicKeysProto(kDefaultExpirationSecs);
  zero_index_keys.mutable_prod_analyzer_key()->set_key_index(0);

  lib::statusor::StatusOr<ParsedKeyset> result =
      ParsePublicKeys(zero_index_keys.SerializeAsString(), system_data::Environment::PROD);

  ASSERT_FALSE(result.ok());
  EXPECT_EQ(result.status().error_code(), StatusCode::INVALID_ARGUMENT);
}

TEST_F(DynamicEncryptedMessageMakerTest,
       ParsePublicKeysNonPositiveExpirationReturnsInvalidArgument) {
  CobaltPublicKeys bad_exp_keys = BuildValidPublicKeysProto(kDefaultExpirationSecs);
  bad_exp_keys.mutable_prod_shuffler_key()->set_expiration_timestamp_secs(0);

  lib::statusor::StatusOr<ParsedKeyset> result =
      ParsePublicKeys(bad_exp_keys.SerializeAsString(), system_data::Environment::PROD);

  ASSERT_FALSE(result.ok());
  EXPECT_EQ(result.status().error_code(), StatusCode::INVALID_ARGUMENT);
}

TEST_F(DynamicEncryptedMessageMakerTest, ParsePublicKeysEmptyTinkKeysetReturnsFailedPrecondition) {
  CobaltPublicKeys empty_tink_keys = BuildValidPublicKeysProto(kDefaultExpirationSecs);
  empty_tink_keys.mutable_prod_shuffler_key()->clear_public_tink_keyset();

  lib::statusor::StatusOr<ParsedKeyset> result =
      ParsePublicKeys(empty_tink_keys.SerializeAsString(), system_data::Environment::PROD);

  ASSERT_FALSE(result.ok());
  EXPECT_EQ(result.status().error_code(), StatusCode::FAILED_PRECONDITION);
}

TEST_F(DynamicEncryptedMessageMakerTest,
       ParsePublicKeysInvalidTinkKeysetReturnsFailedPrecondition) {
  CobaltPublicKeys bad_tink_keys = BuildValidPublicKeysProto(kDefaultExpirationSecs);
  bad_tink_keys.mutable_prod_analyzer_key()->set_public_tink_keyset("not-a-tink-keyset");

  lib::statusor::StatusOr<ParsedKeyset> result =
      ParsePublicKeys(bad_tink_keys.SerializeAsString(), system_data::Environment::PROD);

  ASSERT_FALSE(result.ok());
  EXPECT_EQ(result.status().error_code(), StatusCode::FAILED_PRECONDITION);
}

TEST_F(DynamicEncryptedMessageMakerTest, UninitializedMakerRefusesEncryptionAndReportsNotExpired) {
  FakeSystemClock clock(kInitialTimeSecs);
  DynamicEncryptedMessageMaker maker(&clock);
  Observation obs;
  obs.set_random_id("obs-1");
  EncryptedMessage encrypted;

  EXPECT_FALSE(maker.IsInitialized());
  EXPECT_FALSE(maker.IsExpired());
  EXPECT_EQ(maker.key_index(), 0u);
  EXPECT_EQ(maker.expiration_timestamp_secs(), 0);
  EXPECT_FALSE(maker.Encrypt(obs, &encrypted));
}

TEST_F(DynamicEncryptedMessageMakerTest, UpdateKeyOnUninitializedMakerEnablesEncryption) {
  FakeSystemClock clock(kInitialTimeSecs);
  DynamicEncryptedMessageMaker maker(&clock);
  lib::statusor::StatusOr<ParsedKeyset> parsed = ParsePublicKeys(
      BuildValidPublicKeysBytes(kDefaultExpirationSecs), system_data::Environment::PROD);
  ASSERT_TRUE(parsed.ok());

  maker.UpdateKey(parsed->TakeAnalyzerKey());

  Observation obs;
  obs.set_random_id("obs-1");
  EncryptedMessage encrypted;
  EXPECT_TRUE(maker.IsInitialized());
  EXPECT_FALSE(maker.IsExpired());
  EXPECT_EQ(maker.key_index(), kProdAnalyzerKeyIndex);
  EXPECT_EQ(maker.expiration_timestamp_secs(), kDefaultExpirationSecs);
  EXPECT_TRUE(maker.Encrypt(obs, &encrypted));
  EXPECT_EQ(encrypted.key_index(), kProdAnalyzerKeyIndex);
}

TEST_F(DynamicEncryptedMessageMakerTest, EncryptWithNullOutputReturnsFalse) {
  FakeSystemClock clock(kInitialTimeSecs);
  lib::statusor::StatusOr<ParsedKeyset> parsed = ParsePublicKeys(
      BuildValidPublicKeysBytes(kDefaultExpirationSecs), system_data::Environment::PROD);
  ASSERT_TRUE(parsed.ok());
  DynamicEncryptedMessageMaker maker(parsed->TakeAnalyzerKey(), &clock);
  Observation obs;
  obs.set_random_id("obs-null");

  EXPECT_FALSE(maker.Encrypt(obs, nullptr));
}

TEST_F(DynamicEncryptedMessageMakerTest, EncryptBeforeExpirationSucceeds) {
  FakeSystemClock clock(kBeforeExpirationSecs);
  lib::statusor::StatusOr<ParsedKeyset> parsed = ParsePublicKeys(
      BuildValidPublicKeysBytes(kDefaultExpirationSecs), system_data::Environment::PROD);
  ASSERT_TRUE(parsed.ok());
  DynamicEncryptedMessageMaker maker(parsed->TakeAnalyzerKey(), &clock);
  Observation obs;
  obs.set_random_id("obs-boundary");
  EncryptedMessage encrypted;

  EXPECT_FALSE(maker.IsExpired());
  EXPECT_TRUE(maker.Encrypt(obs, &encrypted));
}

TEST_F(DynamicEncryptedMessageMakerTest, EncryptAtExpirationFailsAndReportsExpired) {
  FakeSystemClock clock(kDefaultExpirationSecs);
  lib::statusor::StatusOr<ParsedKeyset> parsed = ParsePublicKeys(
      BuildValidPublicKeysBytes(kDefaultExpirationSecs), system_data::Environment::PROD);
  ASSERT_TRUE(parsed.ok());
  DynamicEncryptedMessageMaker maker(parsed->TakeAnalyzerKey(), &clock);
  Observation obs;
  obs.set_random_id("obs-boundary");
  EncryptedMessage encrypted;

  EXPECT_TRUE(maker.IsExpired());
  EXPECT_FALSE(maker.Encrypt(obs, &encrypted));
}

TEST_F(DynamicEncryptedMessageMakerTest, EncryptAfterExpirationFailsAndReportsExpired) {
  FakeSystemClock clock(kAfterExpirationSecs);
  lib::statusor::StatusOr<ParsedKeyset> parsed = ParsePublicKeys(
      BuildValidPublicKeysBytes(kDefaultExpirationSecs), system_data::Environment::PROD);
  ASSERT_TRUE(parsed.ok());
  DynamicEncryptedMessageMaker maker(parsed->TakeAnalyzerKey(), &clock);
  Observation obs;
  obs.set_random_id("obs-boundary");
  EncryptedMessage encrypted;

  EXPECT_TRUE(maker.IsExpired());
  EXPECT_FALSE(maker.Encrypt(obs, &encrypted));
}

TEST_F(DynamicEncryptedMessageMakerTest, UpdateKeyOnExpiredMakerRestoresEncryption) {
  FakeSystemClock clock(kAfterExpirationSecs);
  lib::statusor::StatusOr<ParsedKeyset> initial_parsed = ParsePublicKeys(
      BuildValidPublicKeysBytes(kDefaultExpirationSecs), system_data::Environment::PROD);
  ASSERT_TRUE(initial_parsed.ok());
  DynamicEncryptedMessageMaker maker(initial_parsed->TakeAnalyzerKey(), &clock);
  Observation obs;
  obs.set_random_id("obs-rotated");
  EncryptedMessage encrypted;
  ASSERT_TRUE(maker.IsExpired());
  ASSERT_FALSE(maker.Encrypt(obs, &encrypted));

  lib::statusor::StatusOr<ParsedKeyset> fresh_parsed = ParsePublicKeys(
      BuildValidPublicKeysBytes(kLongExpirationSecs), system_data::Environment::DEVEL);
  ASSERT_TRUE(fresh_parsed.ok());
  maker.UpdateKey(fresh_parsed->TakeAnalyzerKey());

  EXPECT_FALSE(maker.IsExpired());
  EXPECT_TRUE(maker.Encrypt(obs, &encrypted));
  EXPECT_EQ(encrypted.key_index(), kDevAnalyzerKeyIndex);
}

TEST_F(DynamicEncryptedMessageMakerTest, ConcurrentEncryptAndUpdateKeyIsThreadSafe) {
  FakeSystemClock clock(kInitialTimeSecs);
  DynamicEncryptedMessageMaker maker(
      ParsedKey(EncryptedMessageMaker::MakeUnencrypted(), kInitialKeyIndex, kLongExpirationSecs),
      &clock);

  std::atomic<bool> stop{false};
  std::vector<std::thread> readers;
  readers.reserve(kNumReaderThreads);
  for (int i = 0; i < kNumReaderThreads; ++i) {
    readers.emplace_back([&maker, &stop]() {
      Observation obs;
      obs.set_random_id("concurrent-obs");
      EncryptedMessage encrypted;
      while (!stop.load()) {
        EXPECT_TRUE(maker.Encrypt(obs, &encrypted));
        EXPECT_GT(maker.key_index(), 0u);
      }
    });
  }

  std::thread writer([&maker]() {
    for (uint32_t idx = kFirstUpdatedKeyIndex; idx <= kMaxConcurrentKeyIndex; ++idx) {
      maker.UpdateKey(
          ParsedKey(EncryptedMessageMaker::MakeUnencrypted(), idx, kLongExpirationSecs + idx));
    }
  });

  writer.join();
  stop.store(true);
  for (auto& reader : readers) {
    reader.join();
  }
  EXPECT_EQ(maker.key_index(), kMaxConcurrentKeyIndex);
}

}  // namespace
}  // namespace cobalt::util
