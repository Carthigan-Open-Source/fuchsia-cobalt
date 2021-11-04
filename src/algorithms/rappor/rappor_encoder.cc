// Copyright 2016 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/algorithms/rappor/rappor_encoder.h"

#include <cstring>
#include <map>
#include <memory>
#include <vector>

#include "src/lib/crypto_util/random.h"
#include "src/logging.h"
#include "src/tracing.h"

namespace cobalt::rappor {

using crypto::byte;
using system_data::ClientSecret;

namespace {

// Returns a human-readable string representation of |value| appropriate
// for debug messages.
std::string DebugString(const ValuePart& value) {
  std::ostringstream stream;
  switch (value.data_case()) {
    case ValuePart::kStringValue:
      stream << "'" << value.string_value() << "'";
      break;
    case ValuePart::kIntValue:
      stream << value.int_value();
      break;
    case ValuePart::kIndexValue:
      stream << "index-" << value.index_value();
      break;
    case ValuePart::kBlobValue:
      stream << "[blob value]";
      break;
    default:
      stream << "unexpected value type";
  }
  return stream.str();
}

// Flips the bits in |data| using the given probabilities and the given RNG.
//
// p = prob_0_becomes_1
// q = prob_1_stays_1
util::Status FlipBits(Prob0Becomes1 p, Prob1Stays1 q, crypto::Random* random, std::string* data) {
  if (p.get() <= 0.0 && q.get() >= 1.0) {
    return util::Status::OkStatus();
  }

  TRACE_DURATION("cobalt_core", "FlipBits", "sz", data->size());
  auto p_mask = std::make_unique<byte[]>(data->size());
  auto q_mask = std::make_unique<byte[]>(data->size());
  if (!random->RandomBits(static_cast<float>(p.get()), p_mask.get(), data->size()) ||
      !random->RandomBits(static_cast<float>(q.get()), q_mask.get(), data->size())) {
    return util::Status(util::StatusCode::INVALID_ARGUMENT,
                        "Data size exceeds maximum supported for bit flipping");
  }

  for (size_t i = 0; i < data->size(); i++) {
    data->at(i) = static_cast<char>((p_mask[i] & ~data->at(i)) | (q_mask[i] & data->at(i)));
  }

  return util::Status::OkStatus();
}

constexpr uint32_t kBitsPerByte = 8;

}  // namespace

BasicRapporEncoder::BasicRapporEncoder(const BasicRapporConfig& config, ClientSecret client_secret)
    : config_(new RapporConfigValidator(config)),
      random_(new crypto::Random()),
      client_secret_(std::move(client_secret)) {}

util::Status BasicRapporEncoder::Encode(const ValuePart& value,
                                        BasicRapporObservation* observation_out) {
  TRACE_DURATION("cobalt_core", "BasicRapporEncoder::Encode");
  std::string data;
  util::Status status = InitializeObservationData(&data);
  if (!status.ok()) {
    return status;
  }

  auto bit_index = config_->bit_index(value);
  if (bit_index == -1) {
    std::stringstream err;
    err << "BasicRapporEncoder::Encode(): The given value was not one of "
        << "the categories: " << DebugString(value);
    LOG(ERROR) << err.str();
    return util::Status(util::StatusCode::INVALID_ARGUMENT, err.str());
  }
  // Indexed from the right, i.e. the least-significant bit.
  uint32_t byte_index = bit_index / kBitsPerByte;
  uint32_t bit_in_byte_index = bit_index % kBitsPerByte;

  // Set the appropriate bit.
  data[data.size() - (byte_index + 1)] = static_cast<char>(1 << bit_in_byte_index);

  // TODO(fxbug.dev/87116): Consider supporting prr in future versions of Cobalt.

  // Randomly flip some of the bits based on the probabilities p and q.
  status = FlipBits(config_->prob_0_becomes_1(), config_->prob_1_stays_1(), random_.get(), &data);
  if (!status.ok()) {
    return status;
  }

  observation_out->set_data(data);
  return util::Status::OkStatus();
}

util::Status BasicRapporEncoder::EncodeNullObservation(BasicRapporObservation* observation_out) {
  std::string data;
  auto status = InitializeObservationData(&data);
  if (!status.ok()) {
    return status;
  }
  // Randomly flip some of the bits based on the probabilities p and q.
  status = FlipBits(config_->prob_0_becomes_1(), config_->prob_1_stays_1(), random_.get(), &data);
  if (!status.ok()) {
    return status;
  }
  observation_out->set_data(data);
  return util::Status::OkStatus();
}

// Initialize |data| to a string of all zero bytes.
// (The C++ Protocol Buffer API uses string to represent an array of bytes.)
util::Status BasicRapporEncoder::InitializeObservationData(std::string* data) {
  if (!config_->valid()) {
    return util::Status(util::StatusCode::OUT_OF_RANGE, "Invalid configuration");
  }
  if (!client_secret_.valid()) {
    std::stringstream err;
    err << "client_secret is not valid";
    LOG(ERROR) << err.str();
    return util::Status(util::StatusCode::OUT_OF_RANGE, err.str());
  }
  uint32_t num_bits = config_->num_bits();
  uint32_t num_bytes = (num_bits + kBitsPerByte - 1) / kBitsPerByte;
  *data = std::string(num_bytes, static_cast<char>(0));
  return util::Status::OkStatus();
}

}  // namespace cobalt::rappor
