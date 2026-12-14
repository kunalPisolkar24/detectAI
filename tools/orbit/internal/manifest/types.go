package manifest

type Manifest struct {
	Version    int                          `yaml:"version"`
	Project    string                       `yaml:"project"`
	Defaults   Defaults                     `yaml:"defaults"`
	Planes     map[string]PlaneConfig       `yaml:"planes"`
	Policies   map[string][]PolicyStatement `yaml:"policies"`
	Schema     Schema                       `yaml:"schema"`
	Layers     []Layer                      `yaml:"layers"`
	Stacks     []Stack                      `yaml:"-"`
	Components []Component                  `yaml:"-"`
	Dir        string                       `yaml:"-"`
}

type Layer struct {
	Name       string        `yaml:"name"`
	Defaults   LayerDefaults `yaml:"defaults"`
	Planes     []string      `yaml:"planes"`
	Stacks     []Stack       `yaml:"stacks"`
	Components []Component   `yaml:"components"`
}

type LayerDefaults struct {
	Inject         []InjectRule `yaml:"inject"`
	RecoveryWindow int          `yaml:"recovery_window"`
}

type Component struct {
	ID        string     `yaml:"id"`
	Label     string     `yaml:"label"`
	Stack     string     `yaml:"stack"`
	Resources []Resource `yaml:"resources"`
	Provides  []string   `yaml:"provides"`
	DependsOn []string   `yaml:"depends_on"`
	Consumes  []Binding  `yaml:"consumes"`
	Rules     []Rule     `yaml:"rules"`
	Compose   string     `yaml:"compose"`
	Layer     string     `yaml:"-"`
	Planes    []string   `yaml:"-"`
}

type Defaults struct {
	Region       string       `yaml:"region"`
	SeederPolicy []string     `yaml:"seeder_policy"`
	Inject       []InjectRule `yaml:"inject"`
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
	Endpoint string `yaml:"endpoint"`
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
	Name           string       `yaml:"name"`
	Slug           string       `yaml:"slug"`
	Driver         string       `yaml:"driver"`
	Region         string       `yaml:"region"`
	SeederRole     string       `yaml:"seeder_role"`
	SeederPolicy   []string     `yaml:"seeder_policy"`
	ValuesFile     string       `yaml:"values"`
	TerraformRoot  string       `yaml:"terraform"`
	Tags           []string     `yaml:"tags"`
	Inject         []InjectRule `yaml:"inject"`
	RecoveryWindow int          `yaml:"-"`
}

func (s Stack) IsObservability() bool {
	return s.Slug == "observability" || s.Name == "observability"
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
	Key      string `yaml:"key"`
	Stack    string `yaml:"stack"`
	Output   string `yaml:"output"`
	Item     string `yaml:"item"`
	Optional bool   `yaml:"optional,omitempty"`
}
