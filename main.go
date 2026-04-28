package main

import (
	_ "embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/moby/patternmatcher"
	"github.com/pkg/errors"
	"go.yaml.in/yaml/v3"
)

type Config struct {
	KeyHeuristicWeight int      `yaml:"key_heuristic_weight"`
	Excludes           []string `yaml:"excludes"`
	Languages          map[string]struct {
		Key      string   `yaml:"key"`
		Includes []string `yaml:"includes"`
		Locale   []string `yaml:"locale"`
	} `yaml:"languages"`
}

func readConfig() (Config, error) {
	var config Config
	yamlData, err := os.ReadFile(".spellr.yml")
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to read config")
	}
	err = yaml.Unmarshal(yamlData, &config)
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to unmarshal config")
	}
	return config, nil
}

//go:embed default.spellr.yml
var defaultConfigData []byte

func readDefaultConfig() (Config, error) {
	var config Config
	err := yaml.Unmarshal(defaultConfigData, &config)
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to unmarshal default config")
	}
	return config, nil
}

func main() {
	os.Chdir("../marketplacer")
	config, err := readConfig()
	if err != nil {
		log.Fatalf("error: %v", err)
	}
	defaultConfig, err := readDefaultConfig()
	if err != nil {
		log.Fatalf("error: %v", err)
	}

	excludes, err := patternmatcher.New(append(config.Excludes, defaultConfig.Excludes...))
	if err != nil {
		log.Fatalf("error: %v", err)
	}

	filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if matched, err := excludes.MatchesOrParentMatches(path); err != nil {
			return err
		} else if matched {
			return nil // TODO: EXCLUDE DIRECTORY
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Ext(path) == ".md" {
			fmt.Println(path)
		}
		return nil
	})
}
