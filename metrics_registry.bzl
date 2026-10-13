# Copyright 2026 The Fuchsia Authors. All rights reserved.
# Use of this source code is governed by a BSD-style license that can be
# found in the LICENSE file.

"""Bazel rules for generating Cobalt metrics registries."""

load("@io_bazel_rules_go//go:def.bzl", "go_library")
load("@rules_cc//cc:defs.bzl", "cc_library")
load("//build/bazel/rules/rust:defs.bzl", "rustc_library")

# LINT.IfChange
def _metrics_registry_gen_impl(ctx):
    out_dir = ctx.outputs.outs[0].dirname

    args = ctx.actions.args()
    args.add("-out_format", ctx.attr.out_format)
    args.add("-out_filename", ctx.attr.out_filename)
    args.add("-out_dir", out_dir)

    if ctx.attr.skip_validation:
        args.add("-skip_validation")

    if ctx.attr.cobalt_features:
        args.add("-features", ",".join(ctx.attr.cobalt_features))

    if ctx.attr.dimension_name_maps_for_metric_ids:
        args.add(
            "-dimension_name_maps_for_metric_ids",
            ",".join(ctx.attr.dimension_name_maps_for_metric_ids),
        )

    if ctx.attr.var_name:
        args.add("-var_name", ctx.attr.var_name)

    for config_dir in ctx.attr.config_dirs:
        args.add("-config_dir", config_dir)

    for exclude_project in ctx.attr.exclude_projects:
        args.add("-exclude_project", exclude_project)

    for exclude_metric in ctx.attr.exclude_metrics:
        args.add("-exclude_metric", exclude_metric)

    if ctx.attr.allow_empty_output:
        args.add("-allow_empty_output")

    if ctx.attr.customer_id:
        args.add("-customer_id", ctx.attr.customer_id)

    if ctx.attr.namespace:
        args.add("-namespace", ctx.attr.namespace)

    if ctx.attr.project_id:
        args.add("-project_id", ctx.attr.project_id)

    if ctx.attr.go_package_name:
        args.add("-go_package", ctx.attr.go_package_name)

    ctx.actions.run(
        outputs = ctx.outputs.outs,
        inputs = ctx.files.data,
        executable = ctx.executable._config_parser,
        arguments = [args],
        mnemonic = "CobaltMetricsRegistry",
        progress_message = "Generating Cobalt metrics registry %{label}",
    )

    return [DefaultInfo(files = depset(ctx.outputs.outs))]

_metrics_registry_gen = rule(
    implementation = _metrics_registry_gen_impl,
    attrs = {
        "allow_empty_output": attr.bool(default = False),
        "config_dirs": attr.string_list(mandatory = True),
        "customer_id": attr.string(default = ""),
        "data": attr.label_list(allow_files = True),
        "dimension_name_maps_for_metric_ids": attr.string_list(default = []),
        "exclude_metrics": attr.string_list(default = []),
        "exclude_projects": attr.string_list(default = []),
        "cobalt_features": attr.string_list(default = []),
        "go_package_name": attr.string(default = ""),
        "namespace": attr.string(default = ""),
        "out_filename": attr.string(mandatory = True),
        "out_format": attr.string(mandatory = True),
        "outs": attr.output_list(mandatory = True),
        "project_id": attr.string(default = ""),
        "skip_validation": attr.bool(default = False),
        "var_name": attr.string(default = ""),
        "_config_parser": attr.label(
            default = "//third_party/cobalt/src/bin/config_parser/src:bin",
            executable = True,
            cfg = "exec",
        ),
    },
)

def metrics_registry(
        name,
        global_registry = False,
        customer_id = None,
        project_id = None,
        namespace = "",
        generate_binarypb = None,
        generate_cc = False,
        generate_go = False,
        go_package_name = None,
        generate_rust = False,
        skip_validation = False,
        features = None,
        var_name = None,
        use_target_name = None,  # buildifier: disable=unused-variable
        output_name = None,
        directories = None,
        exclude_projects = None,
        exclude_metrics = None,
        allow_empty_output = False,
        dimension_name_maps_for_metric_ids = None,
        testonly = False,
        visibility = None):
    """Runs the Cobalt registry parser on either the global registry or a single project.

    Args:
      name: Name of the target.
      global_registry: (default: False) Should generate the global registry.
        Corresponds to `global` in GN (`global` is a reserved keyword in Starlark).
      customer_id: (default: 1) numeric customer_id of the project to generate.
      project_id: numeric project_id of the project to generate the registry of.
      namespace: C++/Rust/Go namespace for generated code.
      generate_binarypb: (default: False for non-global, True for global)
        Should we generate a *.pb file with a binary representation of the registry.
      generate_cc: (default: False) Should we generate a *.cb.h file and a cc_library.
      generate_go: (default: False) Should we generate a *.go file and a go_library.
      go_package_name: Package name when generate_go is True.
      generate_rust: (default: False) Should we generate a rust crate.
      skip_validation: (default: False) Skip validating the config.
      features: (default: []) The list of features to enable.
      var_name: Variable name to be used in the output.
      use_target_name: Ignored (for GN compatibility).
      output_name: Base of the filename for the output. Defaults to `name`.
      directories: (default: ["//third_party/cobalt_config"]) The directories to parse.
      exclude_projects: (default: []) Projects to exclude ("customer_id:project_id").
      exclude_metrics: (default: []) Metrics to exclude ("customer_id:project_id:metric_id").
      allow_empty_output: (default: False) Allow the output file to be empty.
      dimension_name_maps_for_metric_ids: (default: []) Metric ids for which to generate name maps.
      testonly: Standard meaning.
      visibility: Standard meaning.
    """
    if global_registry and customer_id != None:
        fail("'customer_id' must not be defined when 'global_registry' is True")

    if customer_id == None and not global_registry:
        # Customer is Fuchsia
        customer_id = 1

    if (project_id != None) == bool(global_registry):
        fail("Exactly one of 'project_id' or 'global_registry' must be defined")

    if generate_binarypb == None:
        generate_binarypb = global_registry

    if output_name == None:
        output_name = name

    if directories == None:
        cobalt_config_dirs = ["//third_party/cobalt_config"]
    else:
        cobalt_config_dirs = directories

    config_dirs = []
    config_data = []
    for d in cobalt_config_dirs:
        if d == "//third_party/cobalt_config" or d == "third_party/cobalt_config":
            config_dirs.append("third_party/cobalt_config")
            config_data.append("//:cobalt_config_files")
        elif d.startswith("//"):
            config_dirs.append(d[2:].replace(":", "/"))
            if ":" in d:
                config_data.append(d)
        else:
            config_dirs.append(d)

    out_formats = []
    generated_files = []
    cc_source_file = output_name + ".cb.h"
    rust_source_file = output_name + ".rs"
    go_source_file = output_name + ".go"
    if generate_binarypb:
        out_formats.append("bin")
        generated_files.append(output_name + ".pb")
    if generate_cc:
        out_formats.append("cpp")
        generated_files.append(cc_source_file)
    if generate_rust:
        out_formats.append("rust")
        generated_files.append(rust_source_file)
    if generate_go:
        out_formats.append("go")
        generated_files.append(go_source_file)

    out_format = " ".join(out_formats)
    gen_target_name = name + "_gen"
    group_deps = [":" + gen_target_name]
    lang_targets = []

    _metrics_registry_gen(
        name = gen_target_name,
        allow_empty_output = allow_empty_output,
        config_dirs = config_dirs,
        customer_id = str(customer_id) if customer_id != None else "",
        data = config_data,
        dimension_name_maps_for_metric_ids = [
            str(m)
            for m in (dimension_name_maps_for_metric_ids or [])
        ],
        exclude_metrics = exclude_metrics or [],
        exclude_projects = exclude_projects or [],
        cobalt_features = features or [],
        go_package_name = go_package_name or "",
        namespace = namespace,
        out_filename = output_name,
        out_format = out_format,
        outs = generated_files,
        project_id = str(project_id) if project_id != None else "",
        skip_validation = skip_validation,
        testonly = testonly,
        var_name = var_name or "",
        visibility = visibility,
    )

    if generate_cc:
        cclib = name + "_cc"
        group_deps.append(":" + cclib)
        lang_targets.append(":" + cclib)
        cc_library(
            name = cclib,
            hdrs = [":" + cc_source_file],
            testonly = testonly,
            visibility = visibility,
        )

    if generate_rust:
        rustlib = name + "_rustlib"
        group_deps.append(":" + rustlib)
        lang_targets.append(":" + rustlib)
        rustc_library(
            name = rustlib,
            crate_name = name.replace("-", "_"),
            version = "1.0.0",
            edition = "2024",
            crate_root = ":" + rust_source_file,
            srcs = [":" + rust_source_file],
            deps = ["//third_party/cobalt/src/lib/client/rust:cobalt-client"],
            testonly = testonly,
            visibility = visibility,
        )

    if generate_go:
        golib = name + "_golib"
        group_deps.append(":" + golib)
        lang_targets.append(":" + golib)
        go_library(
            name = golib,
            srcs = [":" + go_source_file],
            importpath = name,
            testonly = testonly,
            visibility = visibility,
        )

    if len(lang_targets) == 1 and not generate_binarypb:
        native.alias(
            name = name,
            actual = lang_targets[0],
            testonly = testonly,
            visibility = visibility,
        )
    else:
        native.filegroup(
            name = name,
            srcs = group_deps,
            testonly = testonly,
            visibility = visibility,
        )

# LINT.ThenChange(metrics_registry.gni)
