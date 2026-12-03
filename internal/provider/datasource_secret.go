package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	mamori "mamori.io/mamori-go-client"
)

var _ datasource.DataSourceWithConfigure = &secretDataSource{}

func NewSecretDataSource() datasource.DataSource { return &secretDataSource{} }

type secretDataSource struct{ clientDataSource }

type secretDataModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Value       types.String `tfsdk:"value"`
	Protocol    types.String `tfsdk:"protocol"`
	Username    types.String `tfsdk:"username"`
	Hostname    types.String `tfsdk:"hostname"`
	Description types.String `tfsdk:"description"`
}

func (d *secretDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret"
}

func (d *secretDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	computed := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Description: desc, Computed: true}
	}
	resp.Schema = schema.Schema{
		Description: "Reveals a plain secret from the mamori vault by name. The provider's user needs " +
			"permission to reveal it (mamori_permission type \"secret\"), and each read is a reveal on the server. " +
			"The value is kept in the state, so encrypt or otherwise protect it.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				Description: "Name of the secret.",
				Required:    true,
			},
			"value": schema.StringAttribute{
				Description: "The secret's value.",
				Computed:    true,
				Sensitive:   true,
			},
			"id":          computed("Server-assigned secret id."),
			"protocol":    computed("\"\" (generic), \"db\", \"ssh\" or \"rdp\"."),
			"username":    computed("User name the secret belongs to."),
			"hostname":    computed("Host the secret is for."),
			"description": computed(""),
		},
	}
}

func (d *secretDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg secretDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := cfg.Name.ValueString()

	s, err := d.client.Secrets.GetByName(ctx, name)
	if err != nil {
		if isNotFound(err) {
			resp.Diagnostics.AddError("mamori secret not found",
				"There is no secret named \""+name+"\", or the provider's user may not see it.")
			return
		}
		addError(&resp.Diagnostics, "read", "secret "+name, err)
		return
	}
	if s.Type == mamori.SecretTypeMultiSecret {
		resp.Diagnostics.AddError("mamori secret is multi-part",
			"\""+name+"\" is a multi-part secret; read each of its parts by name instead.")
		return
	}
	row, err := d.client.Secrets.RevealWithID(ctx, s.ID)
	if err != nil {
		addError(&resp.Diagnostics, "reveal", "secret "+name, err)
		return
	}
	if row == nil {
		resp.Diagnostics.AddError("Unable to reveal secret "+name, "The server returned nothing; check the provider's user may reveal it.")
		return
	}

	cfg.ID = types.StringValue(s.ID)
	cfg.Value = types.StringValue(rowString(row, "secret"))
	cfg.Protocol = types.StringValue(string(s.Protocol))
	cfg.Username = types.StringValue(s.Username)
	cfg.Hostname = types.StringValue(s.Hostname)
	cfg.Description = types.StringValue(s.Description)
	resp.Diagnostics.Append(resp.State.Set(ctx, cfg)...)
}
