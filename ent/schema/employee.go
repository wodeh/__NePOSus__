package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Employee represents a staff member who can log in and operate the POS.
type Employee struct {
	ent.Schema
}

// Mixin of the Employee.
func (Employee) Mixin() []ent.Mixin {
	return BaseMixinWithSoftDelete()
}

// Fields of the Employee.
func (Employee) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			MaxLen(64).
			Unique().
			Immutable(),
		field.String("employee_number").
			MaxLen(32).
			Unique().
			NotEmpty().
			Comment("Unique employee number within tenant."),
		field.String("first_name").
			MaxLen(128).
			NotEmpty().
			Comment("First name."),
		field.String("last_name").
			MaxLen(128).
			NotEmpty().
			Comment("Last name."),
		field.String("email").
			MaxLen(255).
			Optional().
			Nillable().
			Comment("Email address."),
		field.String("phone").
			Optional().
			MaxLen(32).
			Nillable().
			Comment("Phone number."),
		field.String("password_hash").
			MaxLen(256).
			NotEmpty().
			Comment("Argon2id password hash."),
		field.Enum("role").
			Values("super_admin", "admin", "manager", "cashier", "waiter", "kitchen", "inventory", "readonly").
			Default("cashier").
			Comment("Role controlling permissions."),
		field.Enum("status").
			Values("active", "inactive", "suspended", "terminated").
			Default("active").
			Comment("Employment status."),
		field.Time("hired_at").
			Optional().
			Nillable().
			Comment("Date of hire."),
		field.Time("terminated_at").
			Optional().
			Nillable().
			Comment("Date of termination."),
		field.String("job_title").
			Optional().
			MaxLen(128).
			Nillable().
			Comment("Job title."),
		field.String("department").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("Department."),
		field.String("pin_code").
			MaxLen(256).
			Optional().
			Nillable().
			Comment("Hashed POS quick-login PIN."),
		field.Bool("can_open_register").
			Default(false).
			Comment("Whether the employee can open the cash drawer."),
		field.Bool("can_apply_discounts").
			Default(false).
			Comment("Whether the employee can apply discounts."),
		field.Float("max_discount_percent").
			Default(0).
			Min(0).
			Max(100).
			Comment("Maximum discount the employee can apply."),
		field.Bool("can_void_transactions").
			Default(false).
			Comment("Whether the employee can void transactions."),
		field.Bool("can_refund").
			Default(false).
			Comment("Whether the employee can process refunds."),
		field.Int64("max_refund_cents").
			Default(0).
			Comment("Maximum refund amount the employee can authorize."),
		field.Bool("can_manage_inventory").
			Default(false).
			Comment("Whether the employee can adjust inventory."),
		field.String("language").
			MaxLen(8).
			Default("en").
			Comment("Preferred UI language."),
		field.Time("last_login_at").
			Optional().
			Nillable().
			Comment("Timestamp of last login."),
		field.String("last_login_ip").
			Optional().
			MaxLen(64).
			Nillable().
			Comment("IP address of last login."),
		field.Int("failed_login_attempts").
			Default(0).
			Comment("Consecutive failed login count."),
		field.Time("locked_until").
			Optional().
			Nillable().
			Comment("Account lockout expiry."),
		field.String("avatar_url").
			Optional().
			MaxLen(512).
			Nillable().
			Comment("Profile avatar URL."),
		field.JSON("permissions_override", []string{}).
			Optional().
			Default([]string{}).
			Comment("Additional permission grants beyond role."),
		field.JSON("permissions_deny", []string{}).
			Optional().
			Default([]string{}).
			Comment("Explicit permission denials."),
		field.JSON("settings", map[string]interface{}{}).
			Optional().
			Default(map[string]interface{}{}).
			Comment("Employee-specific settings."),
	}
}

// Edges of the Employee.
func (Employee) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("transactions", Transaction.Type).
			Comment("Transactions processed by this employee."),
		edge.To("shifts", Shift.Type).
			Comment("Shifts worked by this employee."),
		edge.To("cash_movements", CashMovement.Type).
			Comment("Cash movements performed by this employee."),
	}
}

// Indexes of the Employee.
func (Employee) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("employee_number").
			Unique(),
		index.Fields("email").
			Unique(),
		index.Fields("role"),
		index.Fields("status"),
		index.Fields("tenant_id", "employee_number").
			Unique(),
	}
}
