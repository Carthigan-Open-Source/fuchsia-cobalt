// Copyright 2026 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_LIB_UTIL_REPEATED_ERROR_LOG_LIMITER_H_
#define COBALT_SRC_LIB_UTIL_REPEATED_ERROR_LOG_LIMITER_H_

#include <atomic>
#include <cstdint>

namespace cobalt::util {

// Limits how many times a repeated error is logged. Unlike LOG_FIRST_N, whose
// counter is static and shared by every caller of the same log statement, each
// instance keeps its own count, which Reset() clears.
//
// This class is thread-safe.
class RepeatedErrorLogLimiter {
 public:
  explicit RepeatedErrorLogLimiter(uint32_t max_logs) : max_logs_(max_logs) {}

  RepeatedErrorLogLimiter(const RepeatedErrorLogLimiter&) = delete;
  RepeatedErrorLogLimiter& operator=(const RepeatedErrorLogLimiter&) = delete;

  // Returns true for the first |max_logs| calls since construction or the last
  // Reset(), and false afterwards.
  [[nodiscard]] bool ShouldLog() {
    // Checking load() first stops incrementing once the limit is reached, so
    // the count never overflows.
    return count_.load(std::memory_order_relaxed) < max_logs_ &&
           count_.fetch_add(1, std::memory_order_relaxed) < max_logs_;
  }

  void Reset() { count_.store(0, std::memory_order_relaxed); }

 private:
  const uint32_t max_logs_;
  std::atomic<uint32_t> count_{0};
};

}  // namespace cobalt::util

#endif  // COBALT_SRC_LIB_UTIL_REPEATED_ERROR_LOG_LIMITER_H_
