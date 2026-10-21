// Copyright 2019 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/algorithms/privacy/hash.h"

#include <farmhash.h>

#include <vector>

namespace cobalt {

namespace {

constexpr size_t kBitsPerUint64 = 64;

// Maps [0, 2^64) linearly onto [0, max) without division.
size_t TruncateDigest(const uint64_t digest, const size_t max) {
  return static_cast<size_t>((static_cast<__uint128_t>(digest) * max) >> kBitsPerUint64);
}

}  // namespace

// TODO(https://fxbug.dev/278930401): NOLINTNEXTLINE(bugprone-easily-swappable-parameters)
uint64_t Hash64WithSeed(const uint8_t* data, size_t len, uint64_t seed) {
  std::vector<uint8_t> seeded_data(sizeof(uint64_t) + len);
  *(reinterpret_cast<uint64_t*>(seeded_data.data())) = seed;
  std::copy(data, data + len, seeded_data.data() + sizeof(uint64_t));
  return farmhash::Fingerprint64(reinterpret_cast<char*>(seeded_data.data()), seeded_data.size());
}

uint64_t Hash64WithSeed(const std::string& data, uint64_t seed) {
  return Hash64WithSeed(reinterpret_cast<const uint8_t*>(data.data()), data.size(), seed);
}

size_t TruncatedDigest(const uint8_t* data, size_t len, uint64_t seed, size_t max) {
  return TruncateDigest(Hash64WithSeed(data, len, seed), max);
}

size_t TruncatedDigest(const std::string& data, uint64_t seed, size_t max) {
  return TruncateDigest(Hash64WithSeed(data, seed), max);
}

}  // namespace cobalt
