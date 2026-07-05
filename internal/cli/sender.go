package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/matthogan/emailgpt/internal/safety"
)

func senderCommand(opts *rootOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "sender",
		Aliases: []string{"senders"},
		Short:   "Manage allowed sender addresses",
		Long:    "Manage safety.allowed_senders. Once at least one sender is registered, only registered senders are accepted and responded to.",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "register <email>",
		Short: "Register an allowed sender email address",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			addr, _, ok := safety.NormalizeAddr(args[0])
			if !ok {
				return fmt.Errorf("invalid email address: %s", args[0])
			}
			changed, err := updateAllowedSender(configPath(opts), addr, true)
			if err != nil {
				return err
			}
			if changed {
				fmt.Fprintf(cmd.OutOrStdout(), "registered sender: %s\n", addr)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "sender already registered: %s\n", addr)
			}
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "unregister <email>",
		Short: "Remove an allowed sender email address",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			addr, _, ok := safety.NormalizeAddr(args[0])
			if !ok {
				return fmt.Errorf("invalid email address: %s", args[0])
			}
			changed, err := updateAllowedSender(configPath(opts), addr, false)
			if err != nil {
				return err
			}
			if changed {
				fmt.Fprintf(cmd.OutOrStdout(), "unregistered sender: %s\n", addr)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "sender was not registered: %s\n", addr)
			}
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List registered sender email addresses",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig(opts)
			if err != nil {
				return err
			}
			if len(cfg.Safety.AllowedSenders) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no registered senders; any sender with the subject prefix is currently allowed")
				return nil
			}
			for _, sender := range cfg.Safety.AllowedSenders {
				fmt.Fprintln(cmd.OutOrStdout(), sender)
			}
			return nil
		},
	})
	return cmd
}

func updateAllowedSender(path, addr string, add bool) (bool, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- path is the explicit local config file selected by the user.
	if err != nil {
		return false, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return false, err
	}
	if len(doc.Content) == 0 {
		doc.Kind = yaml.DocumentNode
		doc.Content = []*yaml.Node{{Kind: yaml.MappingNode}}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return false, fmt.Errorf("config root must be a YAML mapping")
	}
	safetyNode := mappingValue(root, "safety")
	if safetyNode == nil {
		safetyNode = &yaml.Node{Kind: yaml.MappingNode}
		root.Content = append(root.Content, scalarNode("safety"), safetyNode)
	}
	if safetyNode.Kind != yaml.MappingNode {
		return false, fmt.Errorf("safety must be a YAML mapping")
	}
	allowed := mappingValue(safetyNode, "allowed_senders")
	if allowed == nil {
		allowed = &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		safetyNode.Content = append(safetyNode.Content, scalarNode("allowed_senders"), allowed)
	}
	if allowed.Kind != yaml.SequenceNode {
		return false, fmt.Errorf("safety.allowed_senders must be a YAML sequence")
	}
	idx := -1
	for i, node := range allowed.Content {
		registered, _, ok := safety.NormalizeAddr(node.Value)
		if ok && registered == addr {
			idx = i
			break
		}
	}
	changed := false
	if add {
		if idx == -1 {
			allowed.Content = append(allowed.Content, scalarNode(addr))
			changed = true
		}
	} else if idx >= 0 {
		allowed.Content = append(allowed.Content[:idx], allowed.Content[idx+1:]...)
		changed = true
	}
	if !changed {
		return false, nil
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return false, err
	}
	return true, os.WriteFile(path, out, 0o600)
}

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func scalarNode(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}
