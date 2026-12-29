// Copyright 2018 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/observation_store/file_observation_store.h"

#include <fstream>
#include <random>
#include <utility>

#include <gmock/gmock.h>
#include <gtest/gtest.h>

#include "src/lib/util/posix_file_system.h"
#include "src/logging.h"
#include "src/observation_store/observation_store.h"
#include "src/observation_store/observation_store_internal.pb.h"
#include "third_party/protobuf/src/src/google/protobuf/util/delimited_message_util.h"

namespace cobalt::observation_store {

using ::testing::MatchesRegex;
using util::PosixFileSystem;

namespace {

const uint32_t kCustomerId = 11;
const uint32_t kProjectId = 12;
const uint32_t kMetricId = 13;

const size_t kMaxBytesPerObservation = 100;
const size_t kMaxBytesPerEnvelope = 400;
const size_t kMaxBytesTotal = 10000;

constexpr char test_dir_base[] = "/tmp/fos_test";

std::string GetTestDirName(const std::string &base) {
  std::stringstream fname;
  fname << base << "_"
        << std::chrono::duration_cast<std::chrono::milliseconds>(
               std::chrono::system_clock::now().time_since_epoch())
               .count();
  return fname.str();
}

class FakeEncryptedMessageMaker : public util::EncryptedMessageMaker {
 public:
  explicit FakeEncryptedMessageMaker(bool should_succeed = true)
      : should_succeed_(should_succeed) {}

  bool Encrypt(const google::protobuf::MessageLite &message,
               EncryptedMessage *encrypted_message) const override {
    if (!should_succeed_) {
      return false;
    }
    std::string serialized;
    if (!message.SerializeToString(&serialized)) {
      return false;
    }
    encrypted_message->set_ciphertext("fake_encrypted:" + serialized);
    return true;
  }

  void set_should_succeed(bool should_succeed) { should_succeed_ = should_succeed; }

 private:
  bool should_succeed_ = true;
};

class FailingDeleteFileSystem : public PosixFileSystem {
 public:
  bool Delete(const std::string &file) override {
    if (fail_deletes_) {
      return false;
    }
    return PosixFileSystem::Delete(file);
  }

  void set_fail_deletes(bool fail_deletes) { fail_deletes_ = fail_deletes; }

 private:
  bool fail_deletes_ = false;
};

}  // namespace

class FileObservationStoreTest : public ::testing::Test {
 public:
  FileObservationStoreTest()
      : test_dir_name_(GetTestDirName(test_dir_base)),
        encrypt_(util::EncryptedMessageMaker::MakeUnencrypted()) {
    EXPECT_TRUE(fs_.MakeDirectory(test_dir_name_));
    MakeStore();
  }

  void MakeStore() {
    store_ = std::make_unique<FileObservationStore>(kMaxBytesPerObservation, kMaxBytesPerEnvelope,
                                                    kMaxBytesTotal, fs_, nullptr, test_dir_name_);
  }

  void TearDown() override {
    store_->DeleteData();
    fs_.Delete(test_dir_name_);
  }

  // Adds an Observation to the FileObservationStore with the given |metric_id|
  // and such that FileObservationStore will consider the size of the
  // Observation to be equal to  |num_bytes|.
  static Status AddObservationToStore(FileObservationStore &store, size_t num_bytes,
                                      uint32_t metric_id = kMetricId,
                                      std::optional<SystemProfile> system_profile = std::nullopt) {
    auto message = std::make_unique<EncryptedMessage>();
    // We subtract 1 from |num_bytes| because FileObservationStore adds one
    // to its definition of size.
    CHECK(num_bytes > 4);
    message->set_ciphertext(std::string(num_bytes - 4, 'x'));
    auto metadata = std::make_unique<ObservationMetadata>();
    metadata->set_customer_id(kCustomerId);
    metadata->set_project_id(kProjectId);
    metadata->set_metric_id(metric_id);

    if (system_profile.has_value()) {
      *metadata->mutable_system_profile() = *system_profile;
    }

    return store.StoreObservation(std::move(message), std::move(metadata), false);
  }

  Status AddObservation(size_t num_bytes, uint32_t metric_id = kMetricId,
                        std::optional<SystemProfile> system_profile = std::nullopt) {
    return AddObservationToStore(*store_, num_bytes, metric_id, std::move(system_profile));
  }

  static std::string FullPath(const FileObservationStore &store, const std::string &file_name) {
    return store.FullPath(file_name);
  }

  static size_t NumFilesTaken(const FileObservationStore &store) {
    return store.protected_fields_.const_lock()->files_taken.size();
  }

 protected:
  PosixFileSystem fs_;
  std::string test_dir_name_;
  std::unique_ptr<FileObservationStore> store_;
  util::PinnedUniquePtr<util::EncryptedMessageMaker> encrypt_;
};

// Adds some small Observations and checks that the count of received
// Observations is incremented correctly. Checks that ResetObservationCount()
// zeros the count.
TEST_F(FileObservationStoreTest, UpdateObservationCount) {
  EXPECT_EQ(store_->num_observations_added(), 0u);
  EXPECT_EQ(StatusCode::OK, AddObservation(40).error_code());
  EXPECT_EQ(store_->num_observations_added(), 1u);
  EXPECT_EQ(StatusCode::OK, AddObservation(40).error_code());
  EXPECT_EQ(store_->num_observations_added(), 2u);
  store_->ResetObservationCounter();
  EXPECT_EQ(store_->num_observations_added(), 0u);
  EXPECT_EQ(StatusCode::FAILED_PRECONDITION,
            AddObservation(kMaxBytesPerObservation + 1).error_code());
  EXPECT_EQ(store_->num_observations_added(), 0u);
}

// Adds a too-big Observation. Checks that a |kObservationTooBig| status is
// returned and that the count of received Observations is not incremented.
TEST_F(FileObservationStoreTest, UpdateObservationCountTooBig) {
  ASSERT_EQ(store_->num_observations_added(), 0u);
  EXPECT_EQ(StatusCode::FAILED_PRECONDITION,
            AddObservation(kMaxBytesPerObservation + 1).error_code());
  EXPECT_EQ(store_->num_observations_added(), 0u);
}

TEST_F(FileObservationStoreTest, AddRetrieveSingleObservation) {
  EXPECT_EQ(StatusCode::OK, AddObservation(50).error_code());
  auto envelope = store_->TakeNextEnvelopeHolder();
  // Since we haven't written kMaxBytesPerEnvelope yet, there are no finalized
  // envelopes, TakeNextEnvelopeHolder should force the active file to finalize.
  EXPECT_NE(envelope, nullptr);
}

TEST_F(FileObservationStoreTest, Disable) {
  EXPECT_EQ(StatusCode::OK, AddObservation(50).error_code());
  store_->Disable(true);
  auto envelope = store_->TakeNextEnvelopeHolder();
  // The observation that was added before the store started ignoring, should still be returned.
  EXPECT_NE(envelope, nullptr);

  EXPECT_EQ(StatusCode::OK, AddObservation(50).error_code());
  envelope = store_->TakeNextEnvelopeHolder();
  // Since the observation was ignored, there should be no envelope to return.
  EXPECT_EQ(envelope, nullptr);

  store_->Disable(false);
  // This should still be null, even though the observation store accepts data again.
  EXPECT_EQ(envelope, nullptr);

  EXPECT_EQ(StatusCode::OK, AddObservation(50).error_code());

  envelope = store_->TakeNextEnvelopeHolder();
  // There should now be data stored.
  EXPECT_NE(envelope, nullptr);
}

TEST_F(FileObservationStoreTest, DeleteData) {
  // Note that kMaxBytesPerObservation = 100 and kMaxBytesPerEnvelope = 400.
  //
  // This will add enough to finalize one envelope, and have another in progress.
  for (int i = 0; i < 6; i++) {
    EXPECT_EQ(StatusCode::OK, AddObservation(kMaxBytesPerObservation).error_code());
  }

  EXPECT_NE(store_->Size(), 0);

  store_->DeleteData();

  EXPECT_EQ(store_->Size(), 0);
  EXPECT_EQ(store_->TakeNextEnvelopeHolder(), nullptr);
}

TEST_F(FileObservationStoreTest, AddRetrieveFullEnvelope) {
  // Note that kMaxBytesPerObservation = 100 and kMaxBytesPerEnvelope = 400.
  for (int i = 0; i < 4; i++) {
    EXPECT_EQ(StatusCode::OK, AddObservation(kMaxBytesPerObservation).error_code());
  }

  auto envelope = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(envelope, nullptr);
  auto read_env = envelope->GetEnvelope(encrypt_.get());
  EXPECT_EQ(read_env.batch_size(), 1);
  EXPECT_EQ(read_env.batch(0).encrypted_observation_size(), 4);
}

TEST_F(FileObservationStoreTest, AddRetrieveMultipleFullEnvelopes) {
  static const int num_envelopes = 5;
  static const int envelope_size = 4;
  for (int i = 0; i < num_envelopes * envelope_size; i++) {
    EXPECT_EQ(StatusCode::OK, AddObservation(100).error_code()) << "i=" << i;
  }

  for (int i = 0; i < num_envelopes; i++) {
    auto envelope = store_->TakeNextEnvelopeHolder();
    ASSERT_NE(envelope, nullptr);
    auto read_env = envelope->GetEnvelope(encrypt_.get());
    ASSERT_EQ(read_env.batch_size(), 1);
    EXPECT_EQ(read_env.batch(0).encrypted_observation_size(), envelope_size);
  }
}

TEST_F(FileObservationStoreTest, Add2FullAndReturn1) {
  for (int i = 0; i < 2 * 4; i++) {
    EXPECT_EQ(StatusCode::OK, AddObservation(100).error_code());
  }

  auto first_envelope = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(first_envelope, nullptr);
  auto second_envelope = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(second_envelope, nullptr);

  // The envelopes were returned, but not dropped, so they stil count in the store.
  EXPECT_FALSE(store_->Empty());

  // Delete the second envelope
  second_envelope = nullptr;
  // One envelope was dropped, but the other wasn't.
  EXPECT_FALSE(store_->Empty());

  store_->ReturnEnvelopeHolder(std::move(first_envelope));
  EXPECT_FALSE(store_->Empty());

  // If we remove the envelope holder again, and drop it, the store should now be empty.
  first_envelope = store_->TakeNextEnvelopeHolder();
  first_envelope = nullptr;
  EXPECT_TRUE(store_->Empty());
}

TEST_F(FileObservationStoreTest, AddWhileEnvelopeTaken) {
  constexpr int kObservationSize = 100;

  // Note that kNumObservationsThatWillFit is discovered by experiment
  // since the precise size of an observation is awkward to arrange since
  // it depends on protobuf serialization.
  constexpr int kNumObservationsThatWillFit = 96;

  // Fill the store until its full.
  for (int i = 0; i < kNumObservationsThatWillFit; i++) {
    EXPECT_EQ(StatusCode::OK, AddObservation(kObservationSize).error_code()) << "i=" << i;
  }

  // Check that kStoreFull is returned repeatedly.
  for (int i = 0; i < 100; i++) {
    EXPECT_EQ(StatusCode::RESOURCE_EXHAUSTED, AddObservation(kObservationSize).error_code())
        << "i=" << i;
  }

  // Now, we take an envelope_holder from the store.
  auto envelope = store_->TakeNextEnvelopeHolder();

  // The store should still be considered full.
  for (int i = 0; i < 100; i++) {
    EXPECT_EQ(StatusCode::RESOURCE_EXHAUSTED, AddObservation(kObservationSize).error_code())
        << "i=" << i;
  }

  // Now we drop the envelope.
  envelope = nullptr;

  // We should be able to add observations again.
  EXPECT_EQ(StatusCode::OK, AddObservation(kObservationSize).error_code());
}

// Tests that kStoreFull is returned when the store becomes full.
TEST_F(FileObservationStoreTest, StoreFull) {
  constexpr int kObservationSize = 100;

  // Note that kNumObservationsThatWillFit is discovered by experiment
  // since the precise size of an observation is awkward to arrange since
  // it depends on protobuf serialization.
  constexpr int kNumObservationsThatWillFit = 96;

  // Fill the store until its full.
  for (int i = 0; i < kNumObservationsThatWillFit; i++) {
    EXPECT_EQ(StatusCode::OK, AddObservation(kObservationSize).error_code()) << "i=" << i;
  }

  // Check that kStoreFull is returned repeatedly.
  for (int i = 0; i < 100; i++) {
    EXPECT_EQ(StatusCode::RESOURCE_EXHAUSTED, AddObservation(kObservationSize).error_code())
        << "i=" << i;
  }

  // Now let's empty the store
  for (int i = 0; i < 100; i++) {
    if (store_->TakeNextEnvelopeHolder() == nullptr) {
      break;
    }
  }
  ASSERT_TRUE(store_->Empty());
  ASSERT_TRUE(store_->TakeNextEnvelopeHolder() == nullptr);

  // Now we do a second slightly more complicated experiment. This time
  // as we are filling the store we also periodically make some withdrawels,
  // but not enough withdrawels to keep the store from becoming full.

  // For each iteration we add kNumStepsPerIteration observations and then
  // we take one envelope. At some point in this process we expect the
  // store to become full. Again these constants are determined by
  // experimentation.
  constexpr int kExpectedFullIteration = 18;
  constexpr int kExpectedFullStep = 6;
  constexpr int kNumStepsPerIteration = 10;

  int iteration = 0;
  int step = 0;
  while (true) {
    if (step == kExpectedFullStep && iteration == kExpectedFullIteration) {
      break;
    }
    ASSERT_EQ(StatusCode::OK, AddObservation(kObservationSize).error_code())
        << "iteration=" << iteration << " step=" << step;
    if (++step == kNumStepsPerIteration - 1) {
      step = 0;
      iteration++;
      ASSERT_TRUE(store_->TakeNextEnvelopeHolder() != nullptr);
    }
  }

  // Check that kStoreFull is returned repeatedly.
  for (int i = 0; i < 100; i++) {
    EXPECT_EQ(StatusCode::RESOURCE_EXHAUSTED, AddObservation(kObservationSize).error_code())
        << "i=" << i;
  }
}

TEST_F(FileObservationStoreTest, RecoverAfterCrashWithNoObservations) {
  EXPECT_TRUE(store_->Empty());

  // Simulate the store crashing.
  store_ = nullptr;

  // Store restarts.
  MakeStore();

  // The store should still be empty.
  EXPECT_TRUE(store_->Empty());
}

TEST_F(FileObservationStoreTest, RecoverAfterCrash) {
  // Add some observations, but not enough to finalize.
  for (int i = 0; i < 3; i++) {
    EXPECT_EQ(StatusCode::OK, AddObservation(100).error_code());
    EXPECT_EQ(store_->ListFinalizedFiles().size(), 0u);
  }

  // Simulate the store crashing.
  store_ = nullptr;

  // Store restarts.
  MakeStore();

  // The store should finalize the in-progress envelope.
  EXPECT_FALSE(store_->Empty());
  EXPECT_EQ(store_->ListFinalizedFiles().size(), 1u);
}

TEST_F(FileObservationStoreTest, IgnoresUnexpectedFiles) {
  {
    std::ofstream dummy(test_dir_name_ + "/BAD_FILE");
  }
  EXPECT_EQ(store_->ListFinalizedFiles().size(), 0u);
  EXPECT_EQ(store_->TakeNextEnvelopeHolder(), nullptr);

  {
    std::ofstream empty_invalid(test_dir_name_ + "/10000000-100000000.data");
  }
  EXPECT_EQ(store_->ListFinalizedFiles().size(), 0u);
  EXPECT_EQ(store_->TakeNextEnvelopeHolder(), nullptr);

  {
    std::ofstream empty_valid(test_dir_name_ + "/1234567890123-1234567890.data");
  }
  EXPECT_EQ(store_->ListFinalizedFiles().size(), 1u);
  EXPECT_NE(store_->TakeNextEnvelopeHolder(), nullptr);
}

TEST_F(FileObservationStoreTest, HandlesCorruptFiles) {
  {
    std::ofstream file(test_dir_name_ + "/1234567890123-1234567890.data");
    file << "CORRUPT DATA!!!";
  }
  EXPECT_EQ(store_->ListFinalizedFiles().size(), 1u);
  auto env = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(env, nullptr);

  auto read_env = env->GetEnvelope(encrypt_.get());
  EXPECT_EQ(read_env.batch_size(), 0);
}

#if __has_feature(address_sanitizer) && defined(__Fuchsia__)
// Skip this test under ASAN in Fuchsia. See: fxbug.dev/42166489
#else
TEST_F(FileObservationStoreTest, StressTest) {
  std::random_device rd;
  for (int i = 0; i < 5000; i++) {  // NOLINT
    // Between 5-15 observations.
    auto observations = (rd() % 10) + 5;
    // Between 50-100 bytes per observation.
    auto size = (rd() % 50) + 50;  // NOLINT
    for (auto j = 0u; j < observations; j++) {
      EXPECT_EQ(StatusCode::OK, AddObservation(size).error_code());
    }

    while (true) {
      auto holder = store_->TakeNextEnvelopeHolder();
      if (holder == nullptr) {
        break;
      }

      auto should_return = rd() % 2;
      if (should_return == 1) {
        store_->ReturnEnvelopeHolder(std::move(holder));
      } else {
        auto env = holder->GetEnvelope(encrypt_.get());
        ASSERT_GT(env.batch_size(), 0);
      }
    }

    ASSERT_EQ(store_->Size(), 0u);
  }
}
#endif

TEST_F(FileObservationStoreTest, CanWriteUnencrypted) {
  auto observation = std::make_unique<Observation>();
  observation->set_random_id("test123");
  observation->mutable_private_index()->set_index(1);

  auto metadata = std::make_unique<ObservationMetadata>();
  metadata->set_customer_id(kCustomerId);
  metadata->set_project_id(kProjectId);
  metadata->set_metric_id(10);

  ASSERT_EQ(
      StatusCode::OK,
      store_->StoreObservation(std::move(observation), std::move(metadata), true).error_code());
}

TEST_F(FileObservationStoreTest, CanReadUnencrypted) {
  auto observation = std::make_unique<Observation>();
  observation->set_random_id("test123");
  observation->mutable_private_index()->set_index(1);

  auto encrypted_obs = std::make_unique<EncryptedMessage>();
  encrypt_->Encrypt(*observation, encrypted_obs.get());

  // Verify that our encrypted observation is non-trivial.
  ASSERT_GT(encrypted_obs->ciphertext().size(), 0);

  auto metadata = std::make_unique<ObservationMetadata>();
  metadata->set_customer_id(kCustomerId);
  metadata->set_project_id(kProjectId);
  metadata->set_metric_id(10);

  ASSERT_EQ(
      StatusCode::OK,
      store_->StoreObservation(std::move(observation), std::move(metadata), true).error_code());

  auto envelope = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(envelope, nullptr);
  auto read_env = envelope->GetEnvelope(encrypt_.get());
  ASSERT_EQ(read_env.batch_size(), 1);
  ASSERT_EQ(read_env.batch(0).encrypted_observation_size(), 1);

  // Verify that we got the observation we expected.
  ASSERT_EQ(read_env.batch(0).encrypted_observation(0).ciphertext(), encrypted_obs->ciphertext());
  ASSERT_EQ(read_env.batch(0).encrypted_observation(0).contribution_id().size(),
            kContributionIdSize);
}

TEST_F(FileObservationStoreTest, CanReadWriteUnencrypted) {
  auto observation = std::make_unique<Observation>();
  observation->set_random_id("test123");
  observation->mutable_private_index()->set_index(1);

  auto encrypted_obs = std::make_unique<EncryptedMessage>();
  encrypt_->Encrypt(*observation, encrypted_obs.get());

  // Verify that our encrypted observation is non-trivial.
  ASSERT_GT(encrypted_obs->ciphertext().size(), 0);

  auto metadata = std::make_unique<ObservationMetadata>();
  metadata->set_customer_id(kCustomerId);
  metadata->set_project_id(kProjectId);
  metadata->set_metric_id(10);

  {
    std::ofstream manual_data(test_dir_name_ + "/1234567890123-1234567890.data");
    google::protobuf::io::OstreamOutputStream outstream(&manual_data);
    FileObservationStoreRecord stored_metadata;
    stored_metadata.mutable_meta_data()->Swap(metadata.get());
    google::protobuf::util::SerializeDelimitedToZeroCopyStream(stored_metadata, &outstream);

    FileObservationStoreRecord stored_observation;
    stored_observation.mutable_unencrypted_observation()->Swap(observation.get());
    google::protobuf::util::SerializeDelimitedToZeroCopyStream(stored_observation, &outstream);
  }

  ASSERT_EQ(store_->ListFinalizedFiles().size(), 1u);
  auto envelope = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(envelope, nullptr);
  auto read_env = envelope->GetEnvelope(encrypt_.get());
  ASSERT_EQ(read_env.batch_size(), 1);
  ASSERT_EQ(read_env.batch(0).encrypted_observation_size(), 1);

  // Verify that we got the observation we expected.
  ASSERT_EQ(read_env.batch(0).encrypted_observation(0).ciphertext(), encrypted_obs->ciphertext());
}

TEST_F(FileObservationStoreTest, MovesSystemProfileToEnvelope) {
  SystemProfile system_profile;
  system_profile.set_system_version("test_system_version");
  EXPECT_EQ(StatusCode::OK,
            AddObservation(kMaxBytesPerObservation, kMetricId, system_profile).error_code());

  std::unique_ptr<ObservationStore::EnvelopeHolder> envelope = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(envelope, nullptr);

  const Envelope read_env = envelope->GetEnvelope(encrypt_.get());
  ASSERT_EQ(read_env.system_profiles_size(), 1);
  EXPECT_EQ(read_env.system_profiles(0).system_version(), "test_system_version");

  ASSERT_EQ(read_env.batch_size(), 1);
  EXPECT_EQ(read_env.batch(0).meta_data().system_profile_index(), 0);
  EXPECT_FALSE(read_env.batch(0).meta_data().has_system_profile());
}

TEST_F(FileObservationStoreTest, WriteUnencryptedVerifyFileSerializationAndReadBack) {
  auto observation = std::make_unique<Observation>();
  observation->set_random_id("unencrypted_obs");
  observation->mutable_private_index()->set_index(42);

  std::string expected_serialized_obs;
  ASSERT_TRUE(observation->SerializeToString(&expected_serialized_obs));

  auto metadata = std::make_unique<ObservationMetadata>();
  metadata->set_customer_id(kCustomerId);
  metadata->set_project_id(kProjectId);
  metadata->set_metric_id(kMetricId);

  ASSERT_EQ(StatusCode::OK, store_
                                ->StoreObservation(std::move(observation), std::move(metadata),
                                                   /*is_contribution=*/true)
                                .error_code());

  // TakeNextEnvelopeHolder finalizes the active file so we can inspect its raw records on disk.
  std::unique_ptr<ObservationStore::EnvelopeHolder> envelope = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(envelope, nullptr);

  std::vector<std::string> finalized_files = store_->ListFinalizedFiles();
  ASSERT_EQ(finalized_files.size(), 1u);

  {
    lib::statusor::StatusOr<util::FileSystem::ProtoInputStreamPtr> iis =
        fs_.NewProtoInputStream(test_dir_name_ + "/" + finalized_files[0]);
    ASSERT_TRUE(iis.ok());

    FileObservationStoreRecord record;
    bool clean_eof = false;

    // First record should be metadata.
    ASSERT_TRUE(
        google::protobuf::util::ParseDelimitedFromZeroCopyStream(&record, iis->get(), &clean_eof));
    EXPECT_TRUE(record.has_meta_data());

    // Second record should be the unencrypted observation (not pre-encrypted).
    record.Clear();
    ASSERT_TRUE(
        google::protobuf::util::ParseDelimitedFromZeroCopyStream(&record, iis->get(), &clean_eof));
    EXPECT_TRUE(record.has_unencrypted_observation());
    EXPECT_FALSE(record.has_encrypted_observation());
    EXPECT_EQ(record.unencrypted_observation().random_id(), "unencrypted_obs");
    EXPECT_EQ(record.unencrypted_observation().private_index().index(), 42u);
    EXPECT_EQ(record.contribution_id().size(), kContributionIdSize);
  }

  FakeEncryptedMessageMaker fake_encrypter(/*should_succeed=*/true);
  const Envelope &read_env = envelope->GetEnvelope(&fake_encrypter);
  EXPECT_FALSE(envelope->has_encryption_failure());
  ASSERT_EQ(read_env.batch_size(), 1);
  ASSERT_EQ(read_env.batch(0).encrypted_observation_size(), 1);
  EXPECT_EQ(read_env.batch(0).encrypted_observation(0).ciphertext(),
            "fake_encrypted:" + expected_serialized_obs);
  EXPECT_EQ(read_env.batch(0).encrypted_observation(0).contribution_id().size(),
            kContributionIdSize);
}

TEST_F(FileObservationStoreTest, MixedRecordsPreservesEncryptedAndEncryptsUnencryptedOnRead) {
  // 1. Store a pre-encrypted observation (simulating records from prior builds).
  auto encrypted_obs = std::make_unique<EncryptedMessage>();
  encrypted_obs->set_ciphertext("pre_encrypted_payload");
  auto metadata1 = std::make_unique<ObservationMetadata>();
  metadata1->set_customer_id(kCustomerId);
  metadata1->set_project_id(kProjectId);
  metadata1->set_metric_id(kMetricId);
  ASSERT_EQ(StatusCode::OK, store_
                                ->StoreObservation(std::move(encrypted_obs), std::move(metadata1),
                                                   /*is_contribution=*/true)
                                .error_code());

  // 2. Store an unencrypted observation (deferred encryption) with is_contribution = true.
  auto unencrypted_obs1 = std::make_unique<Observation>();
  unencrypted_obs1->set_random_id("deferred_obs_1");
  unencrypted_obs1->mutable_private_index()->set_index(7);
  std::string expected_serialized_obs1;
  ASSERT_TRUE(unencrypted_obs1->SerializeToString(&expected_serialized_obs1));

  auto metadata2 = std::make_unique<ObservationMetadata>();
  metadata2->set_customer_id(kCustomerId);
  metadata2->set_project_id(kProjectId);
  metadata2->set_metric_id(kMetricId);
  ASSERT_EQ(StatusCode::OK,
            store_
                ->StoreObservation(std::move(unencrypted_obs1), std::move(metadata2),
                                   /*is_contribution=*/true)
                .error_code());

  // 3. Store a second consecutive unencrypted observation with default index (0) and
  // is_contribution = false to verify that ParseDelimitedFromZeroCopyStream does not merge
  // prior observation state or leak contribution_id across records.
  auto unencrypted_obs2 = std::make_unique<Observation>();
  unencrypted_obs2->set_random_id("deferred_obs_2");
  unencrypted_obs2->mutable_private_index()->set_index(0);
  std::string expected_serialized_obs2;
  ASSERT_TRUE(unencrypted_obs2->SerializeToString(&expected_serialized_obs2));

  auto metadata3 = std::make_unique<ObservationMetadata>();
  metadata3->set_customer_id(kCustomerId);
  metadata3->set_project_id(kProjectId);
  metadata3->set_metric_id(kMetricId);
  ASSERT_EQ(StatusCode::OK,
            store_
                ->StoreObservation(std::move(unencrypted_obs2), std::move(metadata3),
                                   /*is_contribution=*/false)
                .error_code());

  std::unique_ptr<ObservationStore::EnvelopeHolder> envelope = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(envelope, nullptr);

  FakeEncryptedMessageMaker fake_encrypter(/*should_succeed=*/true);
  const Envelope &read_env = envelope->GetEnvelope(&fake_encrypter);
  EXPECT_FALSE(envelope->has_encryption_failure());
  ASSERT_EQ(read_env.batch_size(), 1);
  ASSERT_EQ(read_env.batch(0).encrypted_observation_size(), 3);

  // Pre-encrypted observation passes through untouched.
  EXPECT_EQ(read_env.batch(0).encrypted_observation(0).ciphertext(), "pre_encrypted_payload");
  EXPECT_EQ(read_env.batch(0).encrypted_observation(0).contribution_id().size(),
            kContributionIdSize);

  // First unencrypted observation is encrypted just-in-time on read with its contribution_id.
  EXPECT_EQ(read_env.batch(0).encrypted_observation(1).ciphertext(),
            "fake_encrypted:" + expected_serialized_obs1);
  EXPECT_EQ(read_env.batch(0).encrypted_observation(1).contribution_id().size(),
            kContributionIdSize);

  // Second consecutive unencrypted observation has index=0 and empty contribution_id.
  EXPECT_EQ(read_env.batch(0).encrypted_observation(2).ciphertext(),
            "fake_encrypted:" + expected_serialized_obs2);
  EXPECT_TRUE(read_env.batch(0).encrypted_observation(2).contribution_id().empty());
}

TEST_F(FileObservationStoreTest, EncryptionFailureAbortsEnvelopeAndRetainsObservationsForRetry) {
  // Store both a pre-encrypted and an unencrypted observation to verify that if encryption fails
  // for any observation in the envelope, the entire envelope assembly is aborted and no partial
  // or corrupted batches are emitted.
  auto encrypted_obs = std::make_unique<EncryptedMessage>();
  encrypted_obs->set_ciphertext("pre_encrypted_payload");
  auto metadata1 = std::make_unique<ObservationMetadata>();
  metadata1->set_customer_id(kCustomerId);
  metadata1->set_project_id(kProjectId);
  metadata1->set_metric_id(kMetricId);
  ASSERT_EQ(StatusCode::OK, store_
                                ->StoreObservation(std::move(encrypted_obs), std::move(metadata1),
                                                   /*is_contribution=*/true)
                                .error_code());

  auto unencrypted_obs = std::make_unique<Observation>();
  unencrypted_obs->set_random_id("fail_secure_obs");
  unencrypted_obs->mutable_private_index()->set_index(99);
  std::string expected_serialized_obs;
  ASSERT_TRUE(unencrypted_obs->SerializeToString(&expected_serialized_obs));

  auto metadata2 = std::make_unique<ObservationMetadata>();
  metadata2->set_customer_id(kCustomerId);
  metadata2->set_project_id(kProjectId);
  metadata2->set_metric_id(kMetricId);
  ASSERT_EQ(StatusCode::OK, store_
                                ->StoreObservation(std::move(unencrypted_obs), std::move(metadata2),
                                                   /*is_contribution=*/true)
                                .error_code());

  std::unique_ptr<ObservationStore::EnvelopeHolder> envelope = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(envelope, nullptr);

  // 1. Failing encrypter -> fail-secure: empty envelope returned, has_encryption_failure() is true.
  FakeEncryptedMessageMaker failing_encrypter(/*should_succeed=*/false);
  const Envelope &failed_env = envelope->GetEnvelope(&failing_encrypter);
  EXPECT_TRUE(envelope->has_encryption_failure());
  EXPECT_EQ(failed_env.batch_size(), 0);

  // 2. Return the envelope holder to the store (simulating upload abort) and verify observations
  // remain safely on disk and can be encrypted once a working encrypter is available.
  store_->ReturnEnvelopeHolder(std::move(envelope));
  EXPECT_FALSE(store_->Empty());

  std::unique_ptr<ObservationStore::EnvelopeHolder> retry_envelope =
      store_->TakeNextEnvelopeHolder();
  ASSERT_NE(retry_envelope, nullptr);

  FakeEncryptedMessageMaker working_encrypter(/*should_succeed=*/true);
  const Envelope &recovered_env = retry_envelope->GetEnvelope(&working_encrypter);
  EXPECT_FALSE(retry_envelope->has_encryption_failure());
  ASSERT_EQ(recovered_env.batch_size(), 1);
  ASSERT_EQ(recovered_env.batch(0).encrypted_observation_size(), 2);
  EXPECT_EQ(recovered_env.batch(0).encrypted_observation(0).ciphertext(), "pre_encrypted_payload");
  EXPECT_EQ(recovered_env.batch(0).encrypted_observation(1).ciphertext(),
            "fake_encrypted:" + expected_serialized_obs);
}

TEST_F(FileObservationStoreTest, NullEncrypterAbortsEnvelopeAndSetsEncryptionFailure) {
  auto unencrypted_obs = std::make_unique<Observation>();
  unencrypted_obs->set_random_id("null_encrypter_obs");
  auto metadata = std::make_unique<ObservationMetadata>();
  metadata->set_customer_id(kCustomerId);
  metadata->set_project_id(kProjectId);
  metadata->set_metric_id(kMetricId);
  ASSERT_EQ(StatusCode::OK, store_
                                ->StoreObservation(std::move(unencrypted_obs), std::move(metadata),
                                                   /*is_contribution=*/true)
                                .error_code());

  std::unique_ptr<ObservationStore::EnvelopeHolder> envelope = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(envelope, nullptr);

  const Envelope &null_env = envelope->GetEnvelope(nullptr);
  EXPECT_TRUE(envelope->has_encryption_failure());
  EXPECT_EQ(null_env.batch_size(), 0);
}

TEST_F(FileObservationStoreTest, FilesTakenClearedWhenEnvelopeHolderDestroyed) {
  for (int i = 0; i < 8; i++) {
    ASSERT_EQ(StatusCode::OK, AddObservation(kMaxBytesPerObservation).error_code());
  }

  EXPECT_EQ(NumFilesTaken(*store_), 0u);

  std::unique_ptr<ObservationStore::EnvelopeHolder> first = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(first, nullptr);
  EXPECT_EQ(NumFilesTaken(*store_), 1u);

  std::unique_ptr<ObservationStore::EnvelopeHolder> second = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(second, nullptr);
  EXPECT_EQ(NumFilesTaken(*store_), 2u);

  // Returning and re-taking keeps files_taken accurate.
  store_->ReturnEnvelopeHolder(std::move(first));
  EXPECT_EQ(NumFilesTaken(*store_), 1u);
  first = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(first, nullptr);
  EXPECT_EQ(NumFilesTaken(*store_), 2u);

  // Merging transfers ownership of all filenames to one holder; destroying it erases all of them.
  first->MergeWith(std::move(second));
  EXPECT_EQ(NumFilesTaken(*store_), 2u);

  first.reset();
  EXPECT_EQ(NumFilesTaken(*store_), 0u);
  EXPECT_TRUE(store_->Empty());
}

struct FailingDeleteStoreEnv {
  FailingDeleteFileSystem fs;
  std::string dir;
  FileObservationStore store;

  explicit FailingDeleteStoreEnv(std::string dir_path)
      : dir(std::move(dir_path)),
        store(kMaxBytesPerObservation, kMaxBytesPerEnvelope, kMaxBytesTotal, fs, nullptr, dir) {
    EXPECT_TRUE(fs.MakeDirectory(dir));
  }

  ~FailingDeleteStoreEnv() {
    fs.set_fail_deletes(false);
    store.DeleteData();
    fs.DeleteRecursive(dir);
  }
};

TEST_F(FileObservationStoreTest, DeleteDataBeforeHolderDestroyedDoesNotUnderflow) {
  FailingDeleteStoreEnv env(test_dir_name_ + "_underflow");
  ASSERT_EQ(StatusCode::OK, AddObservationToStore(env.store, 50).error_code());
  std::unique_ptr<ObservationStore::EnvelopeHolder> holder = env.store.TakeNextEnvelopeHolder();
  ASSERT_NE(holder, nullptr);
  ASSERT_GT(env.store.Size(), 0u);
  EXPECT_EQ(NumFilesTaken(env.store), 1u);

  // Fail file deletes during DeleteData() so finalized_bytes resets to 0
  // while the non-empty finalized file stays on disk.
  env.fs.set_fail_deletes(true);
  env.store.DeleteData();
  EXPECT_EQ(NumFilesTaken(env.store), 0u);
  EXPECT_EQ(env.store.Size(), 0u);
  std::vector<std::string> files = env.store.ListFinalizedFiles();
  ASSERT_EQ(files.size(), 1u);
  ASSERT_GT(env.fs.FileSize(FullPath(env.store, files[0])).ConsumeValueOr(0), 0u);

  holder.reset();
  EXPECT_EQ(NumFilesTaken(env.store), 0u);
  EXPECT_EQ(env.store.Size(), 0u);
}

TEST_F(FileObservationStoreTest, FilesTakenClearedWhenTakenFileDeletedExternally) {
  ASSERT_EQ(StatusCode::OK, AddObservation(50).error_code());
  std::unique_ptr<ObservationStore::EnvelopeHolder> holder = store_->TakeNextEnvelopeHolder();
  ASSERT_NE(holder, nullptr);
  EXPECT_EQ(NumFilesTaken(*store_), 1u);

  std::vector<std::string> files = store_->ListFinalizedFiles();
  ASSERT_EQ(files.size(), 1u);
  ASSERT_TRUE(fs_.Delete(FullPath(*store_, files[0])));
  EXPECT_EQ(NumFilesTaken(*store_), 1u);

  holder.reset();
  EXPECT_EQ(NumFilesTaken(*store_), 0u);
}

TEST_F(FileObservationStoreTest, FilesTakenRetainedWhenDeleteFails) {
  FailingDeleteStoreEnv env(test_dir_name_ + "_fail_delete");
  ASSERT_EQ(StatusCode::OK, AddObservationToStore(env.store, 50).error_code());

  std::unique_ptr<ObservationStore::EnvelopeHolder> holder = env.store.TakeNextEnvelopeHolder();
  ASSERT_NE(holder, nullptr);
  ASSERT_GT(env.store.Size(), 0u);
  EXPECT_EQ(NumFilesTaken(env.store), 1u);

  env.fs.set_fail_deletes(true);
  holder.reset();

  // The file could not be deleted: retain its name in files_taken to avoid
  // duplicate uploads, while marking the store empty so ShippingManager idles.
  EXPECT_EQ(NumFilesTaken(env.store), 1u);
  EXPECT_TRUE(env.store.Empty());
  EXPECT_EQ(env.store.TakeNextEnvelopeHolder(), nullptr);

  env.fs.set_fail_deletes(false);
  env.store.DeleteData();
  EXPECT_EQ(NumFilesTaken(env.store), 0u);
  EXPECT_EQ(env.store.Size(), 0u);
}

TEST(FilenameGenerator, PadsTimestamp) {
  EXPECT_THAT(FileObservationStore::FilenameGenerator([] { return 1234; }).GenerateFilename(),
              MatchesRegex(R"(0000000001234-[0-9]{10}.data)"));
  EXPECT_THAT(FileObservationStore::FilenameGenerator([] { return 1234567; }).GenerateFilename(),
              MatchesRegex(R"(0000001234567-[0-9]{10}.data)"));
  EXPECT_THAT(
      FileObservationStore::FilenameGenerator([] { return 1234567890123; }).GenerateFilename(),
      MatchesRegex(R"(1234567890123-[0-9]{10}.data)"));
  EXPECT_THAT(
      FileObservationStore::FilenameGenerator([] { return 12345678901239; }).GenerateFilename(),
      MatchesRegex(R"(1234567890123-[0-9]{10}.data)"));
}

}  // namespace cobalt::observation_store
