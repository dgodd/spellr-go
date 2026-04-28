package main

import (
	"bufio"
	_ "embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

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

func readGitIgnore() ([]string, error) {
	var excludes []string
	file, err := os.Open(".gitignore")
	if err != nil {
		// log.Fatal(err)
		// TODO: CHECK THAT IT WAS A NOT EXIST
		return nil, nil
	}
	defer file.Close() // Ensure the file is closed when the function finishes

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text() // Get the current line as a string
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue // Skip empty lines and comments
		}
		excludes = append(excludes, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	fmt.Println(excludes)
	return excludes, nil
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
	gitIgnoreExcludes, err := readGitIgnore()

	excludes, err := patternmatcher.New(append(append(config.Excludes, defaultConfig.Excludes...), gitIgnoreExcludes...))
	if err != nil {
		log.Fatalf("error: %v", err)
	}

	filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if matched, err := excludes.MatchesOrParentMatches("/" + path); err != nil {
			return err
		} else if matched {
			if d.IsDir() {
				fmt.Println("Skip DIR:", path)
				return fs.SkipDir
			} else {
				fmt.Println("Skip FILE:", path)
				return nil
			}
		}
		if d.IsDir() {
			fmt.Println("DIR:", path)
			return nil
		}
		if filepath.Ext(path) == ".md" {
			fmt.Println("   ", path)
		}
		return nil
	})
}
