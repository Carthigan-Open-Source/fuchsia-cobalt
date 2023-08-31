package config_parser

import (
	"flag"
)

var privacyEncodingParamsFile = flag.String("privacy_encoding_params_file", "", "DEPRECATED: no longer used.")

func PopulatePrivacyParams(configs []ProjectConfigData) error {
	// Reports that use the Poisson encoding scheme must manually specify privacy
	// encoding parameters.
	//
	// TODO(b/278932979): update this comment once Poisson encoding parameters are
	// populated by the registry parser.
	return nil
}
