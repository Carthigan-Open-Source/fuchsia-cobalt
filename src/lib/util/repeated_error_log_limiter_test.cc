// Copyright 2026 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/lib/util/repeated_error_log_limiter.h"

#include <atomic>
#include <cstdint>
#include <thread>
#include <vector>

#include <gtest/gtest.h>

namespace cobalt::util {
namespace {

constexpr uint32_t kMaxLogs = 3;

TEST(RepeatedErrorLogLimiterTest, ShouldLogReturnsTrueOnlyForFirstMaxLogsCalls) {
  RepeatedErrorLogLimiter limiter(kMaxLogs);

  for (uint32_t i = 0; i < kMaxLogs; ++i) {
    EXPECT_TRUE(limiter.ShouldLog()) << "call " << i;
  }
  EXPECT_FALSE(limiter.ShouldLog());
  EXPECT_FALSE(limiter.ShouldLog());
}

TEST(RepeatedErrorLogLimiterTest, ResetAllowsLoggingAgain) {
  RepeatedErrorLogLimiter limiter(kMaxLogs);
  for (uint32_t i = 0; i < kMaxLogs; ++i) {
    ASSERT_TRUE(limiter.ShouldLog());
  }
  ASSERT_FALSE(limiter.ShouldLog());

  limiter.Reset();

  for (uint32_t i = 0; i < kMaxLogs; ++i) {
    EXPECT_TRUE(limiter.ShouldLog()) << "call " << i;
  }
  EXPECT_FALSE(limiter.ShouldLog());
}

TEST(RepeatedErrorLogLimiterTest, InstancesCountIndependently) {
  RepeatedErrorLogLimiter first(kMaxLogs);
  RepeatedErrorLogLimiter second(kMaxLogs);
  for (uint32_t i = 0; i < kMaxLogs; ++i) {
    ASSERT_TRUE(first.ShouldLog());
  }
  ASSERT_FALSE(first.ShouldLog());

  EXPECT_TRUE(second.ShouldLog());
}

TEST(RepeatedErrorLogLimiterTest, ZeroMaxLogsNeverLogs) {
  RepeatedErrorLogLimiter limiter(0);

  EXPECT_FALSE(limiter.ShouldLog());
}

TEST(RepeatedErrorLogLimiterTest, ConcurrentCallsLogExactlyMaxLogsTimes) {
  constexpr int kNumThreads = 8;
  constexpr int kCallsPerThread = 1000;
  RepeatedErrorLogLimiter limiter(kMaxLogs);
  std::atomic<uint32_t> logged{0};

  std::vector<std::thread> threads;
  threads.reserve(kNumThreads);
  for (int t = 0; t < kNumThreads; ++t) {
    threads.emplace_back([&limiter, &logged]() {
      for (int i = 0; i < kCallsPerThread; ++i) {
        if (limiter.ShouldLog()) {
          logged.fetch_add(1);
        }
      }
    });
  }
  for (std::thread& thread : threads) {
    thread.join();
  }

  EXPECT_EQ(logged.load(), kMaxLogs);
}

}  // namespace
}  // namespace cobalt::util
