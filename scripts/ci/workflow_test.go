package ci

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

type step struct {
	Name string
	Uses string
	Run  string
	With map[string]any
	Env  map[string]string
}

type job struct {
	Name     string
	If       string
	RunsOn   string `yaml:"runs-on"`
	Timeout  int    `yaml:"timeout-minutes"`
	Strategy map[string]any
	Env      map[string]string
	Steps    []step
}

type workflow struct {
	Name        string
	On          map[string]any
	Permissions map[string]string
	Concurrency map[string]any
	Env         map[string]string
	Jobs        map[string]job
}

var required = map[string][]string{
	"verify": {
		`test -z "$(gofmt -l agent backend packages/contracts packages/engine scripts | tee /dev/stderr)"`,
		"go mod tidy -diff", "golangci-lint run ./...", "go vet ./...", "go build ./...",
	},
	"test": {
		"docker compose -f deploy/compose/docker-compose.test.yml up --detach --wait",
		"go test -race -count=1 -timeout 15m ./...",
	},
	"recovery": {"tests/recovery/run.sh", "tests/recovery/finds-difference.sh", "ARK_ENGINE_ARCH_COLLECTOR=1 bash tests/engine/run.sh"},
	"kit":      {"tests/recovery/run-kit.sh debian"},
	"agent":    {"bash tests/agent/run.sh"},
	"scan": {
		"scripts/ci/ci-finding-stops-build.sh", "scripts/ci/scan-secrets.sh .", "scripts/ci/scan-packages.sh .",
		"trivy config --config trivy.yaml .", "docker build --file deploy/docker/Dockerfile --tag ark-server:ci .",
		"trivy image --config trivy.yaml ark-server:ci", "scripts/ci/make-sbom.sh",
	},
}

var pinned = regexp.MustCompile(`^[^@]+@[0-9a-f]{40}$`)

func problems(source string) []string {
	var w workflow
	if err := yaml.Load([]byte(source), &w, yaml.WithKnownFields()); err != nil {
		return []string{err.Error()}
	}
	var found []string
	if filter, runs := w.On["pull_request"]; !runs || filter != nil {
		found = append(found, "does not run for every pull request")
	}
	if push := fmt.Sprint(w.On["push"]); push != "map[branches:[main]]" {
		found = append(found, "does not run for every push to main")
	}
	for name, commands := range required {
		if w.Jobs[name].If != "" {
			found = append(found, "can skip the job "+name)
		}
		for _, command := range commands {
			if !slices.ContainsFunc(w.Jobs[name].Steps, func(s step) bool { return s.Run == command && s.Env == nil }) {
				found = append(found, "does not run "+command)
			}
		}
	}
	for _, job := range w.Jobs {
		for _, step := range job.Steps {
			if step.Uses != "" && !pinned.MatchString(step.Uses) {
				found = append(found, "does not pin "+step.Uses)
			}
		}
	}
	return found
}

func TestA10Pipeline(t *testing.T) {
	t.Run("ci-finding-stops-build", func(t *testing.T) {
		raw, err := os.ReadFile("../../.github/workflows/ci.yml")
		if err != nil {
			t.Fatal(err)
		}
		source := string(raw)
		for _, problem := range problems(source) {
			t.Errorf("the workflow %s", problem)
		}
		const scan, packages = "  scan:\n", "        run: scripts/ci/scan-packages.sh .\n"
		for name, change := range map[string][2]string{
			"skipped step":           {packages, packages + "        if: false\n"},
			"step that may fail":     {packages, packages + "        continue-on-error: true\n"},
			"failure that is hidden": {packages, "        run: scripts/ci/scan-packages.sh . || true\n"},
			"step with a variable":   {packages, packages + "        env:\n          TRIVY_EXIT_CODE: \"0\"\n"},
			"missing step":           {packages, "        run: echo scripts/ci/scan-packages.sh .\n"},
			"skipped job":            {scan, scan + "    if: false\n"},
			"job that may fail":      {scan, scan + "    continue-on-error: true\n"},
			"filtered pull requests": {"  pull_request:\n", "  pull_request:\n    paths: [web/**]\n"},
			"filtered pushes":        {"      - main\n", "      - release\n"},
			"movable action":         {"actions/cache@55cc8345863c7cc4c66a329aec7e433d2d1c52a9", "actions/cache@v6"},
		} {
			changed := strings.Replace(source, change[0], change[1], 1)
			if changed == source || len(problems(changed)) == 0 {
				t.Errorf("%s: not found", name)
			}
		}
	})
}
