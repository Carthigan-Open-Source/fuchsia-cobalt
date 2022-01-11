// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation_1_1/local_aggregate_storage/immediate_local_aggregate_storage.h"

#include "absl/strings/numbers.h"
#include "absl/strings/str_cat.h"
#include "src/local_aggregation_1_1/local_aggregate_storage/local_aggregate_storage.h"
#include "src/logger/project_context_factory.h"
#include "src/logging.h"
#include "src/public/lib/registry_identifiers.h"

namespace cobalt::local_aggregation {

ImmediateLocalAggregateStorage::ImmediateLocalAggregateStorage(
    std::string base_directory, util::FileSystem *fs,
    const logger::ProjectContextFactory *global_project_context_factory)
    : base_directory_(std::move(base_directory)),
      fs_(fs),
      proto_store_(fs_),
      global_project_context_factory_(global_project_context_factory) {
  CHECK(global_project_context_factory_)
      << "No global_project_context_factory provided. Cannot initialize store!";

  DeleteOutdatedMetrics();
  MigrateStoredData();
  InitializePersistentStore();
}

void ImmediateLocalAggregateStorage::DeleteData() {
  for (const auto &customer_folder : fs_->ListFiles(base_directory_).ConsumeValueOr({})) {
    fs_->DeleteRecursive(absl::StrCat(base_directory_, "/", customer_folder));
  }
  aggregates_.clear();
}

void ImmediateLocalAggregateStorage::DeleteOutdatedMetrics() {
  for (const auto &customer_folder : fs_->ListFiles(base_directory_).ConsumeValueOr({})) {
    auto customer_dir = absl::StrCat(base_directory_, "/", customer_folder);

    uint32_t customer_id;
    if (!absl::SimpleAtoi(customer_folder, &customer_id)) {
      LOG(WARNING) << "Found bad customer folder name: " << customer_folder;
      continue;
    }

    for (const auto &project_folder : fs_->ListFiles(customer_dir).ConsumeValueOr({})) {
      auto project_dir = absl::StrCat(customer_dir, "/", project_folder);

      uint32_t project_id;
      if (!absl::SimpleAtoi(project_folder, &project_id)) {
        LOG(WARNING) << "Found bad project folder name: " << project_folder;
        continue;
      }

      auto project_context = global_project_context_factory_->NewProjectContext(
          lib::CustomerIdentifier(customer_id).ForProject(project_id));
      if (!project_context) {
        LOG(WARNING) << "Found customer/project that is not present in the registry: ("
                     << customer_id << ", " << project_id << "): Deleting it.";
        if (!fs_->DeleteRecursive(project_dir)) {
          LOG(ERROR) << "Unable to delete project folder";
        }
        continue;
      }

      for (const auto &metric_file : fs_->ListFiles(project_dir).ConsumeValueOr({})) {
        auto metric_filename = absl::StrCat(project_dir, "/", metric_file);

        uint32_t metric_id;
        if (!absl::SimpleAtoi(metric_file, &metric_id)) {
          LOG(WARNING) << "Unable to parse metric file name `" << metric_file << "` as an integer";
          continue;
        }

        if (!project_context->GetMetric(metric_id)) {
          LOG(WARNING) << "Found metric that is not present in the registry: (" << customer_id
                       << ", " << project_id << ", " << metric_id << "): Deleting it.";
          if (!fs_->Delete(metric_filename)) {
            LOG(ERROR) << "Unable to delete metric file";
          }
        }
      }
    }
  }
}

void ImmediateLocalAggregateStorage::MigrateStoredData() {
  for (const auto &project : global_project_context_factory_->ListProjects()) {
    std::string customer_dir = absl::StrCat(base_directory_, "/", project.customer_id());
    if (!fs_->FileExists(customer_dir)) {
      continue;
    }
    std::string project_dir = absl::StrCat(customer_dir, "/", project.project_id());
    if (!fs_->FileExists(project_dir)) {
      continue;
    }
    std::unique_ptr<logger::ProjectContext> ctx =
        global_project_context_factory_->NewProjectContext(project);
    for (lib::MetricIdentifier metric : ctx->ListMetrics()) {
      std::string metric_file = absl::StrCat(project_dir, "/", metric.metric_id());
      if (!fs_->FileExists(metric_file)) {
        continue;
      }
      MetricAggregate metric_aggregate;
      auto status = proto_store_.Read(absl::StrCat(base_directory_, "/", metric.customer_id(), "/",
                                                   metric.project_id(), "/", metric.metric_id()),
                                      &metric_aggregate);
      if (!status.ok()) {
        LOG(ERROR) << "Failed to migrate aggregate file: " << metric.customer_id() << "/"
                   << metric.project_id() << "/" << metric.metric_id() << ": " << status;
        continue;
      }
      bool changed = LocalAggregateStorage::MigrateStoredData(metric_aggregate);
      if (changed) {
        status = proto_store_.Write(absl::StrCat(base_directory_, "/", metric.customer_id(), "/",
                                                 metric.project_id(), "/", metric.metric_id()),
                                    metric_aggregate);
        if (!status.ok()) {
          LOG(ERROR) << "Failed to write migrated aggregate file: " << metric.customer_id() << "/"
                     << metric.project_id() << "/" << metric.metric_id() << ": " << status;
          continue;
        }
        LOG(INFO) << "Migrated the local aggregate file for metric: " << metric;
      }
    }
  }
}

void ImmediateLocalAggregateStorage::InitializePersistentStore() {
  if (!fs_->FileExists(base_directory_)) {
    fs_->MakeDirectory(base_directory_);
  }
  for (const auto &project : global_project_context_factory_->ListProjects()) {
    std::string customer_dir = absl::StrCat(base_directory_, "/", project.customer_id());
    if (!fs_->FileExists(customer_dir)) {
      fs_->MakeDirectory(customer_dir);
    }

    std::string project_dir = absl::StrCat(customer_dir, "/", project.project_id());
    if (!fs_->FileExists(project_dir)) {
      fs_->MakeDirectory(project_dir);
    }

    std::unique_ptr<logger::ProjectContext> ctx =
        global_project_context_factory_->NewProjectContext(project);
    for (lib::MetricIdentifier metric_identifier : ctx->ListMetrics()) {
      std::string metric_file = absl::StrCat(project_dir, "/", metric_identifier.metric_id());
      if (!fs_->FileExists(metric_file)) {
        aggregates_[metric_identifier] = MetricAggregate();
      }
    }
  }
}

lib::statusor::StatusOr<LocalAggregateStorage::MetricAggregateRef>
ImmediateLocalAggregateStorage::GetMetricAggregate(lib::MetricIdentifier metric) {
  // Check if the file has already been read
  auto aggregate = aggregates_.find(metric);
  if (aggregate != aggregates_.end()) {
    return MetricAggregateRef(metric, &aggregate->second, this, mutex_);
  }

  // Try to read the file (if the customer_id/project_id/metric_id tuple actually exists in the
  // registry)
  std::unique_ptr<logger::ProjectContext> ctx =
      global_project_context_factory_->NewProjectContext(metric.project());
  if (!ctx) {
    return util::StatusBuilder(StatusCode::NOT_FOUND, "Project (")
        .AppendMsg(metric.project())
        .AppendMsg(") not found in registry")
        .Build();
  }
  if (!ctx->GetMetric(metric)) {
    return util::StatusBuilder(StatusCode::NOT_FOUND, "Metric id `")
        .AppendMsg(metric.metric_id())
        .AppendMsg("` not found in registry for project (")
        .AppendMsg(metric.project())
        .AppendMsg(")")
        .Build();
  }

  auto status = proto_store_.Read(absl::StrCat(base_directory_, "/", metric.customer_id(), "/",
                                               metric.project_id(), "/", metric.metric_id()),
                                  &aggregates_[metric]);

  if (!status.ok()) {
    LOG(WARNING) << "Failed to load aggregate file: " << metric.customer_id() << "/"
                 << metric.project_id() << "/" << metric.metric_id() << ": " << status;
  }

  return MetricAggregateRef(metric, &aggregates_[metric], this, mutex_);
}

Status ImmediateLocalAggregateStorage::SaveMetricAggregate(lib::MetricIdentifier metric) {
  auto aggregate = aggregates_.find(metric);
  if (aggregate != aggregates_.end()) {
    return proto_store_.Write(absl::StrCat(base_directory_, "/", metric.customer_id(), "/",
                                           metric.project_id(), "/", metric.metric_id()),
                              aggregate->second);
  }
  return Status(StatusCode::NOT_FOUND, "No matching metric aggregate found");
}

}  // namespace cobalt::local_aggregation
