package feature

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// Module represents a named, versioned module in the system.
type Module struct {
	Name         string
	Version      string
	Dependencies []string // names of modules this module depends on
	Description  string
}

// ErrDependencyMissing is returned when a required module dependency is not active.
var ErrDependencyMissing = errors.New("required module dependency is not active")

// ErrCircularDependency is returned when a circular dependency is detected.
var ErrCircularDependency = errors.New("circular module dependency detected")

// ErrModuleNotFound is returned when a module is not registered.
var ErrModuleNotFound = errors.New("module not found in registry")

// DependencyGraph manages the module dependency relationships.
type DependencyGraph struct {
	modules map[string]*Module
	mu      sync.RWMutex
}

// NewDependencyGraph creates a new DependencyGraph.
func NewDependencyGraph() *DependencyGraph {
	return &DependencyGraph{
		modules: make(map[string]*Module),
	}
}

// RegisterModule adds a module to the dependency graph.
func (dg *DependencyGraph) RegisterModule(mod *Module) error {
	if mod == nil {
		return errors.New("module cannot be nil")
	}
	if strings.TrimSpace(mod.Name) == "" {
		return errors.New("module name cannot be empty")
	}

	dg.mu.Lock()
	defer dg.mu.Unlock()

	dg.modules[mod.Name] = mod
	return nil
}

// UnregisterModule removes a module from the dependency graph.
func (dg *DependencyGraph) UnregisterModule(name string) {
	dg.mu.Lock()
	defer dg.mu.Unlock()
	delete(dg.modules, name)
}

// GetModule retrieves a module by name.
func (dg *DependencyGraph) GetModule(name string) (*Module, bool) {
	dg.mu.RLock()
	defer dg.mu.RUnlock()
	mod, ok := dg.modules[name]
	return mod, ok
}

// ValidateDependencies checks that all dependencies for the given active modules
// are satisfied. It returns a detailed error listing any missing or circular dependencies.
func (dg *DependencyGraph) ValidateDependencies(activeModules []string) error {
	dg.mu.RLock()
	defer dg.mu.RUnlock()

	activeSet := make(map[string]bool, len(activeModules))
	for _, m := range activeModules {
		activeSet[m] = true
	}

	// Check for missing dependencies
	var missingDeps []string
	for _, modName := range activeModules {
		mod, ok := dg.modules[modName]
		if !ok {
			return fmt.Errorf("%w: %s", ErrModuleNotFound, modName)
		}
		for _, dep := range mod.Dependencies {
			if !activeSet[dep] {
				missingDeps = append(missingDeps, fmt.Sprintf(
					"module %q requires %q which is not active", modName, dep,
				))
			}
		}
	}
	if len(missingDeps) > 0 {
		return fmt.Errorf("%w: %s", ErrDependencyMissing, strings.Join(missingDeps, "; "))
	}

	// Check for circular dependencies using DFS
	visited := make(map[string]bool)
	recStack := make(map[string]bool)

	var dfs func(string) error
	dfs = func(node string) error {
		visited[node] = true
		recStack[node] = true

		mod, ok := dg.modules[node]
		if !ok {
			return nil // module not registered, skip
		}

		for _, dep := range mod.Dependencies {
			if !visited[dep] {
				if err := dfs(dep); err != nil {
					return err
				}
			} else if recStack[dep] {
				return fmt.Errorf("%w: %s -> %s", ErrCircularDependency, node, dep)
			}
		}

		recStack[node] = false
		return nil
	}

	for _, modName := range activeModules {
		if !visited[modName] {
			if err := dfs(modName); err != nil {
				return err
			}
		}
	}

	return nil
}

// GetDependencyTree returns the full dependency tree for a module (transitive).
func (dg *DependencyGraph) GetDependencyTree(moduleName string) ([]string, error) {
	dg.mu.RLock()
	defer dg.mu.RUnlock()

	mod, ok := dg.modules[moduleName]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrModuleNotFound, moduleName)
	}

	seen := make(map[string]bool)
	var result []string

	var collect func(string)
	collect = func(name string) {
		m, ok := dg.modules[name]
		if !ok {
			return
		}
		for _, dep := range m.Dependencies {
			if !seen[dep] {
				seen[dep] = true
				result = append(result, dep)
				collect(dep)
			}
		}
	}

	for _, dep := range mod.Dependencies {
		if !seen[dep] {
			seen[dep] = true
			result = append(result, dep)
			collect(dep)
		}
	}

	return result, nil
}

// GetModuleOrder returns a valid activation order for the given modules
// based on their dependencies (topological sort).
func (dg *DependencyGraph) GetModuleOrder(moduleNames []string) ([]string, error) {
	dg.mu.RLock()
	defer dg.mu.RUnlock()

	// Build adjacency list and in-degree count
	inDegree := make(map[string]int)
	adj := make(map[string][]string)

	for _, name := range moduleNames {
		if inDegree[name] == 0 {
			inDegree[name] = 0
		}
		mod, ok := dg.modules[name]
		if !ok {
			continue
		}
		for _, dep := range mod.Dependencies {
			// Only consider dependencies within the given set
			for _, mn := range moduleNames {
				if mn == dep {
					adj[dep] = append(adj[dep], name)
					inDegree[name]++
					break
				}
			}
		}
	}

	// Kahn's algorithm
	var queue []string
	for name, degree := range inDegree {
		if degree == 0 {
			queue = append(queue, name)
		}
	}

	var result []string
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		result = append(result, node)

		for _, neighbor := range adj[node] {
			inDegree[neighbor]--
			if inDegree[neighbor] == 0 {
				queue = append(queue, neighbor)
			}
		}
	}

	if len(result) != len(moduleNames) {
		return nil, ErrCircularDependency
	}

	return result, nil
}

// wellKnownModules defines the built-in module registry for NeXuS POS.
var wellKnownModules = []*Module{
	{
		Name:         "core",
		Version:      "1.0.0",
		Dependencies: []string{},
		Description:  "Core POS functionality including transactions, payments, and basic reporting",
	},
	{
		Name:         "inventory",
		Version:      "1.0.0",
		Dependencies: []string{"core"},
		Description:  "Advanced inventory tracking, purchase orders, and stock management",
	},
	{
		Name:         "customer_loyalty",
		Version:      "1.0.0",
		Dependencies: []string{"core"},
		Description:  "Customer management, loyalty programs, and marketing integration",
	},
	{
		Name:         "employee_management",
		Version:      "1.0.0",
		Dependencies: []string{"core"},
		Description:  "Employee RBAC, scheduling, time tracking, and payroll integration",
	},
	{
		Name:         "kitchen_display",
		Version:      "1.0.0",
		Dependencies: []string{"core", "restaurant"},
		Description:  "Kitchen display system for order management",
	},
	{
		Name:         "restaurant",
		Version:      "1.0.0",
		Dependencies: []string{"core"},
		Description:  "Restaurant-specific features: table management, courses, tips",
	},
	{
		Name:         "retail",
		Version:      "1.0.0",
		Dependencies: []string{"core"},
		Description:  "Retail-specific features: barcodes, matrix items, layaway",
	},
	{
		Name:         "hospitality",
		Version:      "1.0.0",
		Dependencies: []string{"core", "customer_loyalty"},
		Description:  "Hotel/resort features: PMS integration, room charges, folios",
	},
	{
		Name:         "service",
		Version:      "1.0.0",
		Dependencies: []string{"core", "customer_loyalty"},
		Description:  "Service business features: appointments, resources, memberships",
	},
	{
		Name:         "advanced_reporting",
		Version:      "1.0.0",
		Dependencies: []string{"core"},
		Description:  "Advanced analytics, custom reports, and business intelligence",
	},
	{
		Name:         "ecommerce",
		Version:      "1.0.0",
		Dependencies: []string{"core", "inventory"},
		Description:  "E-commerce synchronization and online store integration",
	},
	{
		Name:         "multi_location",
		Version:      "1.0.0",
		Dependencies: []string{"core"},
		Description:  "Multi-location management, transfers, and consolidated reporting",
	},
	{
		Name:         "gift_cards",
		Version:      "1.0.0",
		Dependencies: []string{"core", "customer_loyalty"},
		Description:  "Gift card issuance, redemption, and tracking",
	},
	{
		Name:         "hardware_integration",
		Version:      "1.0.0",
		Dependencies: []string{"core"},
		Description:  "Hardware device drivers: printers, scanners, terminals, displays",
	},
	{
		Name:         "pms_integration",
		Version:      "1.0.0",
		Dependencies: []string{"hospitality"},
		Description:  "Property Management System integration for hospitality",
	},
}

// RegisterWellKnownModules registers all built-in modules into the given dependency graph.
func RegisterWellKnownModules(dg *DependencyGraph) error {
	for _, mod := range wellKnownModules {
		if err := dg.RegisterModule(mod); err != nil {
			return fmt.Errorf("failed to register module %q: %w", mod.Name, err)
		}
	}
	return nil
}
