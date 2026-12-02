package manifest

type Manifest struct {
	Version    int                    `yaml:"version"`
	Defaults   Defaults               `yaml:"defaults"`
	Planes     map[string]PlaneConfig `yaml:"planes"`
	Schema     Schema                 `yaml:"schema"`
	Stacks     []Stack                `yaml:"stacks"`
	Components []Component            `yaml:"components"`
	Dir        string                 `yaml:"-"`
}

type Component struct {
	ID        string              `yaml:"id"`
	Layer     string              `yaml:"layer"`
	Label     string              `yaml:"label"`
	Stack     string              `yaml:"stack"`
	Resources []ComponentResource `yaml:"resources"`
	Provides  []string            `yaml:"provides"`
	DependsOn []string            `yaml:"depends_on"`
	Compose   string              `yaml:"compose"`
}

type ComponentResource struct {
	Type string `yaml:"type"`
	Name string `yaml:"name"`
}

type Defaults struct {
	Region         string            `yaml:"region"`
	RecoveryWindow int               `yaml:"recovery_window"`
	Inject         []InjectRule      `yaml:"inject"`
	SeederPolicy   []PolicyStatement `yaml:"seeder_policy"`
}

type PolicyStatement struct {
	Sid       string   `yaml:"sid"`
	Actions   []string `yaml:"actions"`
	Resources []string `yaml:"resources"`
}

type InjectRule struct {
	Var      string   `yaml:"var"`
	Value    any      `yaml:"value"`
	Values   string   `yaml:"values"`
	Manifest string   `yaml:"manifest"`
	Planes   []string `yaml:"planes"`
	Default  any      `yaml:"default"`
	Format   string   `yaml:"format"`
}

type PlaneConfig struct {
	Endpoint string                       `yaml:"endpoint"`
	Outputs  map[string]map[string]string `yaml:"outputs"`
}

type Schema struct {
	Resources map[string]ResourceSchema `yaml:"resources"`
}

type ResourceSchema struct {
	Planes     []string               `yaml:"planes"`
	TFModule   string                 `yaml:"tf_module"`
	TFVar      string                 `yaml:"tf_var"`
	TFVarShape string                 `yaml:"tf_var_shape"`
	Attributes map[string]FieldSchema `yaml:"attributes"`
}

type FieldSchema struct {
	Type     string   `yaml:"type"`
	Required bool     `yaml:"required"`
	Pattern  string   `yaml:"pattern"`
	Enum     []string `yaml:"enum"`
	Min      *float64 `yaml:"min"`
	Max      *float64 `yaml:"max"`
	Ref      string   `yaml:"ref"`
}

type Stack struct {
	Name          string            `yaml:"name"`
	Slug          string            `yaml:"slug"`
	Driver        string            `yaml:"driver"`
	Region        string            `yaml:"region"`
	SeederRole    string            `yaml:"seeder_role"`
	SeederPolicy  []PolicyStatement `yaml:"seeder_policy"`
	ValuesFile    string            `yaml:"values"`
	TerraformRoot string            `yaml:"terraform"`
	Tags          []string          `yaml:"tags"`
	DependsOn     []string          `yaml:"depends_on"`
	Consumes      []Binding         `yaml:"consumes"`
	Resources     []Resource        `yaml:"resources"`
	Rules         []Rule            `yaml:"rules"`
	Inject        []InjectRule      `yaml:"inject"`
}

type Resource struct {
	Type       string         `yaml:"type"`
	Name       string         `yaml:"name"`
	Attributes map[string]any `yaml:"attributes"`
}

type Rule struct {
	Kind   string         `yaml:"kind"`
	Params map[string]any `yaml:",inline"`
}

type Binding struct {
	Key    string `yaml:"key"`
	Stack  string `yaml:"stack"`
	Output string `yaml:"output"`
	Item   string `yaml:"item"`
}
