package cli

import (
	"bufio"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/tanvoxyz/tanvo/apps/server/internal/app"
	"github.com/tanvoxyz/tanvo/apps/server/internal/config"
	"github.com/tanvoxyz/tanvo/libs/auth"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
)

// Environment variables of `tanvo admin bootstrap`'s secrets, which stay
// off the command line.
const (
	// BootstrapPasswordEnv is the admin user's password, unless
	// --password-stdin is given.
	BootstrapPasswordEnv = "TANVO_BOOTSTRAP_PASSWORD"
	// BootstrapAPIKeyEnv is an API key the organization must have.
	BootstrapAPIKeyEnv = "TANVO_BOOTSTRAP_API_KEY"
	// CellAdminKeyEnv is the private key `tanvo admin cell-admin-token`
	// signs with, as <key id>:<seed>.
	CellAdminKeyEnv = "TANVO_CELL_ADMIN_KEY"
)

func newAdmin(env *Env, file *string) *cobra.Command {
	admin := &cobra.Command{
		Use:   "admin",
		Short: "Administer the installation",
		Args:  cobra.NoArgs,
	}
	admin.AddCommand(newBootstrap(env, file), newServiceTokenKey(env, file), newGrantAnalytics(env, file), newOrg(env, file),
		newCellAdminToken(env))
	return admin
}

func newServiceTokenKey(env *Env, file *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "service-token-key",
		Short: "Manage the keys signing the service tokens of the enterprise services",
		Args:  cobra.NoArgs,
	}
	var keyID string
	generate := &cobra.Command{
		Use:   "generate",
		Short: "Print a new service token signing key",
		Long: "Print a new Ed25519 key as <key id>:<seed>, the seed in base64url without padding. Put it first in\n" +
			"$TANVO_SERVICE_TOKEN_KEYS (comma-separated) to sign with it; keep the previous key after it until the\n" +
			"tokens it signed have expired (15 minutes). The output is a secret.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			k, err := auth.GenerateServiceTokenKey(rand.Reader, keyID)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), k.Encode())
			return err
		},
	}
	generate.Flags().StringVar(&keyID, "key-id", "", "ID of the key: letters, digits, - or _ (default: 8 random hexadecimal digits)")
	public := &cobra.Command{
		Use:   "public",
		Short: "Print the public keys of the configured service token keys",
		Long: "Print, comma-separated, <key id>:<public key> for each key of $TANVO_SERVICE_TOKEN_KEYS, the public key in\n" +
			"base64url without padding: the value of the enterprise services' $TANVO_ANALYTICS_TOKEN_KEYS.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, warnings, err := config.Load(config.Source{Environ: env.Environ, File: *file})
			if err != nil {
				return err
			}
			for _, w := range warnings {
				fmt.Fprintln(cmd.ErrOrStderr(), "config: "+w)
			}
			keys, err := cfg.ServiceTokenKeyList()
			if err != nil {
				return err
			}
			if len(keys) == 0 {
				return errors.New("no service token key: set $TANVO_SERVICE_TOKEN_KEYS (tanvo admin service-token-key generate)")
			}
			pubs := make([]string, len(keys))
			for i, k := range keys {
				pubs[i] = k.Public().String()
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), strings.Join(pubs, ","))
			return err
		},
	}
	cmd.AddCommand(generate, public)
	return cmd
}

func newCellAdminToken(env *Env) *cobra.Command {
	var cell, subject string
	var ttl time.Duration
	cmd := &cobra.Command{
		Use:   "cell-admin-token",
		Short: "Print a token of the cell admin service",
		Long: "Print a cell admin token signed with $" + CellAdminKeyEnv + " (<key id>:<seed>, from\n" +
			"`tanvo admin service-token-key generate`), for the installations whose $TANVO_CELL_ADMIN_PUBLIC_KEYS\n" +
			"holds its public key. It administers the cell --cell, or any cell when --cell is empty, until it\n" +
			"expires. The output is a secret.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			entry := strings.TrimSpace(lookupEnv(env, CellAdminKeyEnv))
			if entry == "" {
				return fmt.Errorf("no cell admin key: set $%s", CellAdminKeyEnv)
			}
			key, err := auth.ParseServiceTokenKey(entry)
			if err != nil {
				return fmt.Errorf("$%s: %w", CellAdminKeyEnv, err)
			}
			signer, err := auth.NewCellAdminSigner(cell, key, core.SystemClock{})
			if err != nil {
				return err
			}
			tok, _, err := signer.Issue(cell, subject, ttl)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), tok)
			return err
		},
	}
	cmd.Flags().StringVar(&cell, "cell", "", "TANVO_CELL_ID of the installation (default: any cell)")
	cmd.Flags().StringVar(&subject, "subject", "operator", "caller named in the logs")
	cmd.Flags().DurationVar(&ttl, "ttl", auth.DefaultCellAdminTokenTTL, "validity of the token")
	return cmd
}

func newGrantAnalytics(env *Env, file *string) *cobra.Command {
	var schema string
	cmd := &cobra.Command{
		Use:   "grant-analytics <role>",
		Short: "Let a database role run the enterprise analytics service",
		Long: "In the core database, create the schema --schema owned by <role>, which the analytics service migrates,\n" +
			"and grant <role> USAGE on the core schema and SELECT on the export views (exports_*) and on the tables\n" +
			"they read, as the views are security_invoker. The role must exist and must not bypass row-level\n" +
			"security: it reads the rows of the organization it sets as tanvo.organization_id in each transaction.\n" +
			"Running it again, after a migration adds views, grants what they need.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			ctx := cmd.Context()
			cfg, tel, err := setup(ctx, env, *file, "admin")
			if err != nil {
				return err
			}
			defer shutdownTelemetry(ctx, tel)
			res, err := app.GrantAnalytics(ctx, cfg, args[0], schema, tel.TracerProvider, tel.MeterProvider)
			if err != nil {
				tel.Logger.ErrorContext(ctx, "tanvo: grant analytics", "error", err)
				return err
			}
			tel.Logger.InfoContext(ctx, "tanvo: grant analytics done", "role", args[0], "schema", schema, "views", len(res.Views), "tables", len(res.Tables))
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "core_schema: %s\nanalytics_schema: %s\nviews: %s\ntables: %s\n",
				res.CoreSchema, schema, strings.Join(res.Views, ","), strings.Join(res.Tables, ","))
			return err
		},
	}
	cmd.Flags().StringVar(&schema, "schema", app.DefaultAnalyticsSchema, "schema of the analytics service, created owned by <role>")
	return cmd
}

func newOrg(env *Env, file *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "org",
		Short: "Administer the organizations of the installation",
		Args:  cobra.NoArgs,
	}
	var epoch int64
	setState := &cobra.Command{
		Use:   "set-state <organization id> <active|read_only|moved>",
		Short: "Set the lifecycle state of an organization",
		Long: "Set the lifecycle state of an organization in this installation. A read_only organization serves reads\n" +
			"and refuses writes, ingestion and provider webhooks with a retry, and its jobs wait; a moved one is\n" +
			"refused everything, and its jobs and clock work are dropped. --epoch sets the placement epoch, which\n" +
			"never decreases; requests routed with another epoch in X-Tanvo-Cell-Epoch are refused. The servers\n" +
			"see the change within two seconds.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			ctx := cmd.Context()
			org, err := core.ParseID[core.OrganizationID](args[0])
			if err != nil {
				return fmt.Errorf("organization id %q: %w", args[0], err)
			}
			state, err := organization.ParseLifecycle(args[1])
			if err != nil {
				return err
			}
			cfg, tel, err := setup(ctx, env, *file, "admin")
			if err != nil {
				return err
			}
			defer shutdownTelemetry(ctx, tel)
			p, err := app.SetOrganizationState(ctx, cfg, org, state, epoch, tel.TracerProvider, tel.MeterProvider)
			if err != nil {
				tel.Logger.ErrorContext(ctx, "tanvo: set organization state", "organization_id", org.String(), "error", err)
				return err
			}
			tel.Logger.InfoContext(ctx, "tanvo: organization state set", "organization_id", org.String(), "state", string(p.Lifecycle), "epoch", p.Epoch)
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "organization_id: %s\nstate: %s\nepoch: %d\n", org, p.Lifecycle, p.Epoch)
			return err
		},
	}
	setState.Flags().Int64Var(&epoch, "epoch", 0, "placement epoch to set, at least the current one (default: keep it)")
	cmd.AddCommand(setState, newOrgMove(env, file), newOrgPurge(env, file))
	return cmd
}

func newOrgMove(env *Env, file *string) *cobra.Command {
	var (
		in          app.MoveInput
		target      string
		recoverMove bool
	)
	cmd := &cobra.Command{
		Use:   "move <organization id>",
		Short: "Move an organization to another installation",
		Long: "Move an organization from this installation to the one configured by --target-config, a TOML file\n" +
			"read without the environment (cloud §7.4). Both databases are reached through\n" +
			"TANVO_DATABASE_DIRECT_URL, else TANVO_DATABASE_URL, as a role that owns the tables and may replicate;\n" +
			"the source runs PostgreSQL 15 or later with wal_level=logical. The organization's rows are copied by\n" +
			"logical replication, and its files and ClickHouse rows by copy, while it stays active. It is then\n" +
			"read-only, for under a minute usually, until its ingestion, running jobs and replication settle and\n" +
			"its pending jobs are moved; it ends active at the next epoch in the target and moved here. A failure\n" +
			"before the switch deletes the copy and leaves it active here. Its data here stays until\n" +
			"`tanvo admin org purge`.\n\n" +
			"With --recover it finishes a move whose process stopped instead: when the target holds the\n" +
			"organization at a later epoch, it is marked moved here; otherwise the copy is deleted and it is active\n" +
			"here again. It prints the outcome, completed or rolled_back, and refuses while a move of the\n" +
			"organization runs.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			ctx := cmd.Context()
			if in.Org, err = core.ParseID[core.OrganizationID](args[0]); err != nil {
				return fmt.Errorf("organization id %q: %w", args[0], err)
			}
			cfg, tel, err := setup(ctx, env, *file, "admin")
			if err != nil {
				return err
			}
			defer shutdownTelemetry(ctx, tel)
			if target == "" {
				return errors.New("--target-config is required")
			}
			in.Source = cfg
			if in.Target, _, err = config.Load(config.Source{Environ: []string{}, File: target}); err != nil {
				return fmt.Errorf("target: %w", err)
			}
			in.Log = tel.Logger
			if recoverMove {
				out, epoch, err := app.RecoverMove(ctx, in, tel.TracerProvider, tel.MeterProvider)
				if err != nil {
					return err
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "organization_id: %s\noutcome: %s\nepoch: %d\n", in.Org, out, epoch)
				return err
			}
			rep, err := app.MoveOrganization(ctx, in, tel.TracerProvider, tel.MeterProvider)
			if err != nil {
				return err
			}
			var rows int64
			for _, n := range rep.Rows {
				rows += n
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "organization_id: %s\nepoch: %d\nrows: %d\nusers: %d\nfiles: %d\njobs: %d\npause: %s\n",
				in.Org, rep.Epoch, rows, rep.Users, max(rep.Blobs, 0), rep.Jobs, rep.Pause.Round(time.Millisecond))
			return err
		},
	}
	cmd.Flags().StringVar(&target, "target-config", "", "TOML configuration of the target installation (required)")
	cmd.Flags().StringVar(&in.SourceConninfo, "source-conninfo", "", "this database as the target's PostgreSQL server reaches it (default: this installation's URL)")
	cmd.Flags().StringVar(&in.ClickHouseSource, "clickhouse-source", "", "host:port of this ClickHouse server's native protocol as the target's reaches it (default: the same server)")
	cmd.Flags().BoolVar(&in.ClickHouseSecure, "clickhouse-secure", false, "reach --clickhouse-source with TLS")
	cmd.Flags().DurationVar(&in.Timeout, "timeout", 5*time.Minute, "longest the organization stays read-only before the move is rolled back")
	cmd.Flags().DurationVar(&in.CopyTimeout, "copy-timeout", time.Hour, "longest the initial copy takes before the move is rolled back")
	cmd.Flags().BoolVar(&recoverMove, "recover", false, "finish a move whose process stopped: complete it if the target took over, else roll it back")
	return cmd
}

func newOrgPurge(env *Env, file *string) *cobra.Command {
	return &cobra.Command{
		Use:   "purge <organization id>",
		Short: "Delete the data of an organization moved out of the installation",
		Long: "Delete the rows, ClickHouse rows and files of an organization moved out of this installation, once\n" +
			"its retention period has elapsed (cloud §7.4). The users stay. It refuses an organization not moved.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			ctx := cmd.Context()
			org, err := core.ParseID[core.OrganizationID](args[0])
			if err != nil {
				return fmt.Errorf("organization id %q: %w", args[0], err)
			}
			cfg, tel, err := setup(ctx, env, *file, "admin")
			if err != nil {
				return err
			}
			defer shutdownTelemetry(ctx, tel)
			rep, err := app.PurgeOrganization(ctx, cfg, org, tel.Logger, tel.TracerProvider, tel.MeterProvider)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "organization_id: %s\nrows: %d\nfiles: %d\n", org, rep.Rows, rep.Blobs)
			return err
		},
	}
}

func newBootstrap(env *Env, file *string) *cobra.Command {
	var (
		in            app.BootstrapInput
		passwordStdin bool
	)
	cmd := &cobra.Command{
		Use:   "bootstrap",
		Short: "Ensure an organization, its admin user and an API key exist",
		Long: "Find or create the organization named --organization-name with its default billing entity, the user\n" +
			"--email with an admin membership in it, and an API key. An existing user keeps its password. The\n" +
			"password of a created user is read from stdin with --password-stdin, else from $" + BootstrapPasswordEnv + ".\n" +
			"$" + BootstrapAPIKeyEnv + ", when set, is an API key the organization must have; otherwise a key is\n" +
			"generated when the organization has none, and printed once. Running it again changes nothing.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) (err error) {
			ctx := cmd.Context()
			in.Password, in.APIKey = lookupEnv(env, BootstrapPasswordEnv), lookupEnv(env, BootstrapAPIKeyEnv)
			if passwordStdin {
				line, rerr := bufio.NewReader(env.Stdin).ReadString('\n')
				if rerr != nil && (!errors.Is(rerr, io.EOF) || line == "") {
					return fmt.Errorf("--password-stdin: read the password: %w", rerr)
				}
				in.Password = strings.TrimRight(line, "\r\n")
			}
			if in.Password == "" {
				return fmt.Errorf("bootstrap: a password is required (--password-stdin or $%s)", BootstrapPasswordEnv)
			}
			cfg, tel, err := setup(ctx, env, *file, "admin")
			if err != nil {
				return err
			}
			defer shutdownTelemetry(ctx, tel)
			res, err := app.Bootstrap(ctx, cfg, in, tel.TracerProvider, tel.MeterProvider)
			if err != nil {
				tel.Logger.ErrorContext(ctx, "tanvo: bootstrap", "error", err)
				return err
			}
			tel.Logger.InfoContext(ctx, "tanvo: bootstrap done", "organization_id", res.Organization.ID.String(), "created", res.Created)
			out := cmd.OutOrStdout()
			if _, err := fmt.Fprintf(out, "organization_id: %s\nuser_id: %s\n", res.Organization.ID, res.User.ID); err != nil {
				return err
			}
			if res.APIKey != "" {
				_, err = fmt.Fprintf(out, "api_key: %s\n", res.APIKey)
			}
			return err
		},
	}
	cmd.Flags().StringVar(&in.OrganizationName, "organization-name", "", "name of the organization (required)")
	cmd.Flags().StringVar(&in.Email, "email", "", "email of the admin user (required)")
	cmd.Flags().BoolVar(&passwordStdin, "password-stdin", false, "read the admin user's password from the first line of stdin")
	_ = cmd.MarkFlagRequired("organization-name")
	_ = cmd.MarkFlagRequired("email")
	return cmd
}

// lookupEnv returns the variable key of env.Environ (os.Environ when nil).
func lookupEnv(env *Env, key string) string {
	if env.Environ == nil {
		return os.Getenv(key)
	}
	var v string
	for _, kv := range env.Environ {
		if k, val, ok := strings.Cut(kv, "="); ok && k == key {
			v = val
		}
	}
	return v
}
