// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/public/cobalt_config.h"

#include <gtest/gtest.h>

namespace cobalt {

TEST(TargetPipelineTest, ClearcutProd) {
  TargetPipeline pipeline(system_data::Environment::PROD, /*shuffler_encryption_key=*/"",
                          /*analyzer_encryption_key=*/"", /*http_client=*/nullptr);
  ASSERT_EQ(pipeline.clearcut_endpoint(), kProductionClearcutEndpoint);
}

TEST(TargetPipelineTest, ClearcutDevel) {
  TargetPipeline pipeline(system_data::Environment::DEVEL, /*shuffler_encryption_key=*/"",
                          /*analyzer_encryption_key=*/"", /*http_client=*/nullptr);
  ASSERT_EQ(pipeline.clearcut_endpoint(), kDefaultClearcutEndpoint);
}

TEST(TargetPipelineTest, TakeEncryptedMessageMakersWhenUnsetReturnsNull) {
  TargetPipeline pipeline(system_data::Environment::PROD, /*shuffler_encryption_key=*/"",
                          /*analyzer_encryption_key=*/"", /*http_client=*/nullptr);
  EXPECT_EQ(pipeline.TakeShufflerEncryptedMessageMaker(), nullptr);
  EXPECT_EQ(pipeline.TakeAnalyzerEncryptedMessageMaker(), nullptr);
}

TEST(TargetPipelineTest, TakeEncryptedMessageMakersTransfersOwnershipOnce) {
  TargetPipeline pipeline(system_data::Environment::PROD, /*shuffler_encryption_key=*/"",
                          /*analyzer_encryption_key=*/"", /*http_client=*/nullptr);
  auto shuffler_maker = std::make_unique<util::UnencryptedMessageMaker>();
  const util::EncryptedMessageMaker* expected_shuffler = shuffler_maker.get();
  auto analyzer_maker = std::make_unique<util::UnencryptedMessageMaker>();
  const util::EncryptedMessageMaker* expected_analyzer = analyzer_maker.get();

  pipeline.SetShufflerEncryptedMessageMaker(std::move(shuffler_maker));
  pipeline.SetAnalyzerEncryptedMessageMaker(std::move(analyzer_maker));

  EXPECT_EQ(pipeline.TakeShufflerEncryptedMessageMaker().get(), expected_shuffler);
  EXPECT_EQ(pipeline.TakeAnalyzerEncryptedMessageMaker().get(), expected_analyzer);
  EXPECT_EQ(pipeline.TakeShufflerEncryptedMessageMaker(), nullptr);
  EXPECT_EQ(pipeline.TakeAnalyzerEncryptedMessageMaker(), nullptr);
}

}  // namespace cobalt
