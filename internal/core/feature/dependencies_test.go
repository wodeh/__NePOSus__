package feature

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewDependencyGraph(t *testing.T) {
	dg := NewDependencyGraph()
	require.NotNil(t, dg)
	require.NotNil(t, dg.modules)
}

func TestRegisterModule(t *testing.T) {
	dg := NewDependencyGraph()

	mod := &Module{
		Name:         "test-module",
		Version:      "1.0.0",
		Dependencies: []string{},
		Description:  "Test module",
	}

	err := dg.RegisterModule(mod)
	require.NoError(t, err)

	retrieved, ok := dg.GetModule("test-module")
	assert.True(t, ok)
	assert.Equal(t, mod, retrieved)
}

func TestRegisterModuleNil(t *testing.T) {
	dg := NewDependencyGraph()
	err := dg.RegisterModule(nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be nil")
}

func TestRegisterModuleEmptyName(t *testing.T) {
	dg := NewDependencyGraph()
	err := dg.RegisterModule(&Module{Name: "   "})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be empty")
}

func TestValidateDependencies_Satisfied(t *testing.T) {
	dg := NewDependencyGraph()

	dg.RegisterModule(&Module{Name: "core", Dependencies: []string{}})
	dg.RegisterModule(&Module{Name: "inventory", Dependencies: []string{"core"}})
	dg.RegisterModule(&Module{Name: "ecommerce", Dependencies: []string{"core", "inventory"}})

	err := dg.ValidateDependencies([]string{"core", "inventory", "ecommerce"})
	assert.NoError(t, err)
}

func TestValidateDependencies_Missing(t *testing.T) {
	dg := NewDependencyGraph()

	dg.RegisterModule(&Module{Name: "core", Dependencies: []string{}})
	dg.RegisterModule(&Module{Name: "inventory", Dependencies: []string{"core"}})
	dg.RegisterModule(&Module{Name: "ecommerce", Dependencies: []string{"core", "inventory"}})

	err := dg.ValidateDependencies([]string{"core", "ecommerce"})
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrDependencyMissing)
}

func TestValidateDependencies_Circular(t *testing.T) {
	dg := NewDependencyGraph()

	dg.RegisterModule(&Module{Name: "a", Dependencies: []string{"c"}})
	dg.RegisterModule(&Module{Name: "b", Dependencies: []string{"a"}})
	dg.RegisterModule(&Module{Name: "c", Dependencies: []string{"b"}})

	err := dg.ValidateDependencies([]string{"a", "b", "c"})
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrCircularDependency)
}

func TestValidateDependencies_NotFound(t *testing.T) {
	dg := NewDependencyGraph()

	err := dg.ValidateDependencies([]string{"nonexistent"})
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrModuleNotFound)
}

func TestGetDependencyTree(t *testing.T) {
	dg := NewDependencyGraph()

	dg.RegisterModule(&Module{Name: "core", Dependencies: []string{}})
	dg.RegisterModule(&Module{Name: "inventory", Dependencies: []string{"core"}})
	dg.RegisterModule(&Module{Name: "ecommerce", Dependencies: []string{"core", "inventory"}})

	tree, err := dg.GetDependencyTree("ecommerce")
	require.NoError(t, err)
	assert.Len(t, tree, 2) // core and inventory
	assert.Contains(t, tree, "core")
	assert.Contains(t, tree, "inventory")
}

func TestGetModuleOrder(t *testing.T) {
	dg := NewDependencyGraph()

	dg.RegisterModule(&Module{Name: "core", Dependencies: []string{}})
	dg.RegisterModule(&Module{Name: "inventory", Dependencies: []string{"core"}})
	dg.RegisterModule(&Module{Name: "ecommerce", Dependencies: []string{"core", "inventory"}})

	order, err := dg.GetModuleOrder([]string{"ecommerce", "core", "inventory"})
	require.NoError(t, err)
	assert.Len(t, order, 3)
	assert.Equal(t, "core", order[0])
	// inventory should come before ecommerce
	coreIdx := -1
	invIdx := -1
	ecomIdx := -1
	for i, m := range order {
		switch m {
		case "core":
			coreIdx = i
		case "inventory":
			invIdx = i
		case "ecommerce":
			ecomIdx = i
		}
	}
	assert.True(t, coreIdx < invIdx)
	assert.True(t, invIdx < ecomIdx)
}

func TestGetModuleOrder_Circular(t *testing.T) {
	dg := NewDependencyGraph()

	dg.RegisterModule(&Module{Name: "a", Dependencies: []string{"b"}})
	dg.RegisterModule(&Module{Name: "b", Dependencies: []string{"a"}})

	order, err := dg.GetModuleOrder([]string{"a", "b"})
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrCircularDependency)
	assert.Nil(t, order)
}

func TestRegisterWellKnownModules(t *testing.T) {
	dg := NewDependencyGraph()
	err := RegisterWellKnownModules(dg)
	require.NoError(t, err)

	// Verify core modules are registered
	modules := []string{"core", "inventory", "customer_loyalty", "restaurant", "retail", "hospitality"}
	for _, name := range modules {
		mod, ok := dg.GetModule(name)
		assert.True(t, ok, "module %s should be registered", name)
		assert.NotNil(t, mod, "module %s should not be nil", name)
	}
}
