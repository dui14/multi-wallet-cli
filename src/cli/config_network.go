package cli

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/AlecAivazis/survey/v2"

	"multi-wallet-cli/app/configsvc"
	"multi-wallet-cli/cli/render"
	"multi-wallet-cli/cli/theme"
	"multi-wallet-cli/infra/config"
	"multi-wallet-cli/infra/i18n"
	"multi-wallet-cli/infra/logging"
)

type networkDraft struct {
	name     string
	chainID  string
	vmType   string
	symbol   string
	decimals string
	explorer string
	rpcs     []string
	sources  []string
	warnings []configsvc.Warning
}

func (a *App) runManageNetworks(ctx context.Context) error {
	for {
		choice, err := a.askManageNetworksMenu()
		if err != nil {
			return err
		}
		switch choice {
		case manageList:
			if err := printNetworkList(); err != nil {
				return err
			}
		case manageAdd:
			if err := a.runAddNetwork(ctx); err != nil {
				return err
			}
		case manageDelete:
			if err := a.runDeleteNetwork(ctx); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

func printNetworkList() error {
	networks, err := config.LoadNetworks(".")
	if err != nil {
		return err
	}
	if len(networks) == 0 {
		fmt.Println(theme.Info(i18n.T("config.list_network.empty")))
		return nil
	}
	networkListTable(networks).Render()
	return nil
}

func (a *App) askManageNetworksMenu() (string, error) {
	options := []string{i18n.T("config.list_network"), i18n.T("config.add_network"), i18n.T("config.delete_network"), i18n.T("config.network.back")}
	values := map[string]string{
		options[0]: manageList,
		options[1]: manageAdd,
		options[2]: manageDelete,
		options[3]: menuBack,
	}
	answer := ""
	if err := survey.AskOne(&survey.Select{Message: i18n.T("config.network.manage_menu"), Options: options}, &answer, theme.SurveyOpts()...); err != nil {
		return "", handleSurveyError(err)
	}
	return values[answer], nil
}

func (a *App) runDeleteNetwork(ctx context.Context) error {
	networks, err := config.LoadNetworks(".")
	if err != nil {
		return err
	}
	slugs := make([]string, 0, len(networks))
	for slug := range networks {
		slugs = append(slugs, slug)
	}
	sort.Strings(slugs)
	if len(slugs) == 0 {
		fmt.Println(theme.Info(i18n.T("config.delete_network.empty")))
		return nil
	}
	options := append([]string{}, slugs...)
	options = append(options, i18n.T("config.network.back"))
	choice := ""
	if err := survey.AskOne(&survey.Select{Message: i18n.T("config.delete_network.prompt"), Options: options}, &choice, theme.SurveyOpts()...); err != nil {
		return handleSurveyError(err)
	}
	if choice == i18n.T("config.network.back") {
		return nil
	}
	confirm := false
	if err := survey.AskOne(&survey.Confirm{Message: fmt.Sprintf(i18n.T("config.delete_network.confirm"), choice), Default: false}, &confirm, theme.SurveyOpts()...); err != nil {
		return handleSurveyError(err)
	}
	if !confirm {
		return nil
	}
	if err := a.config.DeleteNetwork(ctx, choice); err != nil {
		return err
	}
	if err := a.reloadRegistries(); err != nil {
		return err
	}
	fmt.Println(theme.Success(fmt.Sprintf(i18n.T("config.delete_network.saved"), choice)))
	return nil
}

func (a *App) runAddNetwork(ctx context.Context) error {
	fmt.Println()
	fmt.Println(theme.Title(i18n.T("config.network.title")))
	fmt.Println(theme.Warning(i18n.T("config.network_warning")))
	chainID, rpcs, err := a.askNetworkScanInput()
	if err != nil {
		return err
	}
	spin := render.StartSpinner(i18n.T("config.network.scanning"))
	suggestion, err := a.config.SuggestNetwork(ctx, chainID, rpcs)
	if err != nil {
		spin.Error(err.Error())
		return nil
	}
	spin.Success(i18n.T("config.network.scanned"))
	draft := draftFromSuggestion(suggestion)
	for {
		printNetworkSummary(draft)
		choice, err := a.askNetworkAction()
		if err != nil {
			return err
		}
		switch choice {
		case menuSave:
			done, err := a.saveNetwork(ctx, draft)
			if err != nil {
				return err
			}
			if done {
				return nil
			}
		case menuBack:
			return nil
		case menuEdit:
			if err := a.editNetworkField(draft); err != nil {
				return err
			}
		}
	}
}

func draftFromSuggestion(suggestion configsvc.NetworkSuggestion) *networkDraft {
	decimals := ""
	if suggestion.Draft.NativeSymbol != "" {
		decimals = strconv.Itoa(int(suggestion.Draft.NativeDecimals))
	}
	return &networkDraft{
		name:     suggestion.Draft.Name,
		chainID:  strconv.FormatInt(suggestion.Draft.ChainID, 10),
		vmType:   suggestion.Draft.VMType,
		symbol:   suggestion.Draft.NativeSymbol,
		decimals: decimals,
		explorer: suggestion.Draft.Explorer,
		rpcs:     suggestion.Draft.RPCs,
		sources:  suggestion.Sources,
		warnings: suggestion.Warnings,
	}
}

func (a *App) askNetworkScanInput() (int64, []string, error) {
	chainText := ""
	chainOpts := append([]survey.AskOpt{}, theme.SurveyOpts()...)
	chainOpts = append(chainOpts, survey.WithValidator(validateChainIDInput))
	chainPrompt := &survey.Input{Message: i18n.T("config.network.chain_id") + " (" + i18n.T("config.network.chain_id.hint") + ")"}
	if err := survey.AskOne(chainPrompt, &chainText, chainOpts...); err != nil {
		return 0, nil, handleSurveyError(err)
	}
	chainID, err := strconv.ParseInt(strings.TrimSpace(chainText), 10, 64)
	if err != nil {
		return 0, nil, err
	}
	rpcText := ""
	rpcPrompt := &survey.Input{Message: i18n.T("config.network.rpc_list") + " (" + i18n.T("config.network.rpc_list.hint") + ")"}
	if err := survey.AskOne(rpcPrompt, &rpcText, theme.SurveyOpts()...); err != nil {
		return 0, nil, handleSurveyError(err)
	}
	return chainID, splitRPCList(rpcText), nil
}

func validateChainIDInput(value any) error {
	text, _ := value.(string)
	parsed, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil || parsed <= 0 {
		return fmt.Errorf("%s %s", i18n.T("config.network.chain_id"), i18n.T("config.network.invalid"))
	}
	return nil
}

func splitRPCList(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
}

const (
	menuSave      = "__save__"
	menuBack      = "__back__"
	menuEdit      = "__edit__"
	manageList    = "__manage_list__"
	manageAdd     = "__manage_add__"
	manageDelete  = "__manage_delete__"
	fieldName     = "__name__"
	fieldVMType   = "__vmtype__"
	fieldSymbol   = "__symbol__"
	fieldDecimals = "__decimals__"
	fieldExplorer = "__explorer__"
	fieldRPC      = "__rpc__"
)

func (a *App) askNetworkAction() (string, error) {
	options := []string{
		i18n.T("config.network.save"),
		i18n.T("config.network.edit_field"),
		i18n.T("config.network.back"),
	}
	values := map[string]string{
		options[0]: menuSave,
		options[1]: menuEdit,
		options[2]: menuBack,
	}
	answer := ""
	if err := survey.AskOne(&survey.Select{Message: i18n.T("config.network.action"), Options: options}, &answer, theme.SurveyOpts()...); err != nil {
		return "", handleSurveyError(err)
	}
	return values[answer], nil
}

func (a *App) editNetworkField(draft *networkDraft) error {
	options := []string{
		fieldLabel(i18n.T("config.network.name"), draft.name),
		fieldLabel(i18n.T("config.network.vm_type"), draft.vmType),
		fieldLabel(i18n.T("config.network.symbol"), draft.symbol),
		fieldLabel(i18n.T("config.network.decimals"), draft.decimals),
		fieldLabel(i18n.T("config.network.explorer"), draft.explorer),
		fieldLabel(i18n.T("config.network.rpc"), rpcSummary(draft.rpcs)),
		i18n.T("config.network.back"),
	}
	values := map[string]string{
		options[0]: fieldName,
		options[1]: fieldVMType,
		options[2]: fieldSymbol,
		options[3]: fieldDecimals,
		options[4]: fieldExplorer,
		options[5]: fieldRPC,
		options[6]: menuBack,
	}
	answer := ""
	if err := survey.AskOne(&survey.Select{Message: i18n.T("config.network.menu"), Options: options}, &answer, theme.SurveyOpts()...); err != nil {
		return handleSurveyError(err)
	}
	switch values[answer] {
	case fieldName:
		return a.editNetworkText(i18n.T("config.network.name"), i18n.T("config.network.name.hint"), draft.name, true, &draft.name)
	case fieldVMType:
		return a.editNetworkVMType(draft)
	case fieldSymbol:
		return a.editNetworkText(i18n.T("config.network.symbol"), i18n.T("config.network.symbol.hint"), draft.symbol, true, &draft.symbol)
	case fieldDecimals:
		return a.editNetworkText(i18n.T("config.network.decimals"), i18n.T("config.network.decimals.hint"), draft.decimals, true, &draft.decimals)
	case fieldExplorer:
		return a.editNetworkText(i18n.T("config.network.explorer"), i18n.T("config.network.explorer.hint"), draft.explorer, false, &draft.explorer)
	case fieldRPC:
		return a.manageNetworkRPCs(draft)
	}
	return nil
}

func fieldLabel(label, value string) string {
	shown := strings.TrimSpace(value)
	if shown == "" {
		shown = "-"
	}
	return label + ": " + theme.Value(shown)
}

func rpcSummary(rpcs []string) string {
	if len(rpcs) == 0 {
		return i18n.T("config.network.rpc.none")
	}
	return strconv.Itoa(len(rpcs))
}

func (a *App) editNetworkText(label, hint, current string, required bool, target *string) error {
	message := label + " (" + hint + ")"
	answer := current
	opts := append([]survey.AskOpt{}, theme.SurveyOpts()...)
	if required {
		opts = append(opts, survey.WithValidator(survey.Required))
	}
	if err := survey.AskOne(&survey.Input{Message: message, Default: current, Help: theme.Help(hint)}, &answer, opts...); err != nil {
		return handleSurveyError(err)
	}
	*target = strings.TrimSpace(answer)
	return nil
}

func (a *App) editNetworkVMType(draft *networkDraft) error {
	options := []string{"evm", "svm", "tvm", "move"}
	answer := draft.vmType
	if answer == "" {
		answer = options[0]
	}
	if err := survey.AskOne(&survey.Select{Message: i18n.T("config.network.vm_type") + " (" + i18n.T("config.network.vm_type.hint") + ")", Options: options, Default: answer}, &answer, theme.SurveyOpts()...); err != nil {
		return handleSurveyError(err)
	}
	draft.vmType = answer
	return nil
}

func (a *App) manageNetworkRPCs(draft *networkDraft) error {
	for {
		options := []string{i18n.T("config.network.add_rpc")}
		if len(draft.rpcs) > 0 {
			options = append(options, i18n.T("config.network.remove_rpc"))
		}
		options = append(options, i18n.T("config.network.done"))
		choice := ""
		if err := survey.AskOne(&survey.Select{Message: i18n.T("config.network.manage") + " (" + rpcSummary(draft.rpcs) + ")", Options: options}, &choice, theme.SurveyOpts()...); err != nil {
			return handleSurveyError(err)
		}
		switch choice {
		case i18n.T("config.network.add_rpc"):
			if err := a.addNetworkRPC(draft); err != nil {
				return err
			}
		case i18n.T("config.network.remove_rpc"):
			if err := a.removeNetworkRPC(draft); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

func (a *App) addNetworkRPC(draft *networkDraft) error {
	index := len(draft.rpcs) + 1
	message := fmt.Sprintf(i18n.T("config.network.rpc.entry"), index) + " (" + i18n.T("config.network.rpc.hint") + ")"
	answer := ""
	if err := survey.AskOne(&survey.Input{Message: message}, &answer, theme.SurveyOpts()...); err != nil {
		return handleSurveyError(err)
	}
	trimmed := strings.TrimSpace(answer)
	if trimmed == "" {
		return nil
	}
	draft.rpcs = append(draft.rpcs, trimmed)
	return a.addNetworkRPC(draft)
}

func (a *App) removeNetworkRPC(draft *networkDraft) error {
	options := make([]string, 0, len(draft.rpcs)+1)
	byLabel := make(map[string]int, len(draft.rpcs))
	for index, rpc := range draft.rpcs {
		label := fmt.Sprintf("%d. %s", index+1, logging.MaskRPCURL(rpc))
		options = append(options, label)
		byLabel[label] = index
	}
	options = append(options, i18n.T("config.network.back"))
	choice := ""
	if err := survey.AskOne(&survey.Select{Message: i18n.T("config.network.remove_rpc"), Options: options}, &choice, theme.SurveyOpts()...); err != nil {
		return handleSurveyError(err)
	}
	removeIndex, ok := byLabel[choice]
	if !ok {
		return nil
	}
	remaining := make([]string, 0, len(draft.rpcs))
	for index, rpc := range draft.rpcs {
		if index != removeIndex {
			remaining = append(remaining, rpc)
		}
	}
	draft.rpcs = remaining
	return nil
}

func (a *App) saveNetwork(ctx context.Context, draft *networkDraft) (bool, error) {
	for _, required := range []struct{ label, value string }{
		{i18n.T("config.network.name"), draft.name},
		{i18n.T("config.network.vm_type"), draft.vmType},
		{i18n.T("config.network.symbol"), draft.symbol},
	} {
		if strings.TrimSpace(required.value) == "" {
			fmt.Println(theme.Error(fmt.Sprintf(i18n.T("config.network.required"), required.label)))
			return false, nil
		}
	}
	chainID, err := parseNetworkInt(draft.chainID, i18n.T("config.network.chain_id"))
	if err != nil {
		fmt.Println(theme.Error(err.Error()))
		return false, nil
	}
	decimals, err := parseNetworkDecimals(draft.decimals)
	if err != nil {
		fmt.Println(theme.Error(err.Error()))
		return false, nil
	}
	spin := render.StartSpinner(i18n.T("config.network.validating"))
	added, err := a.config.AddNetwork(ctx, configsvc.NetworkDraft{
		Name:           draft.name,
		ChainID:        chainID,
		VMType:         draft.vmType,
		NativeSymbol:   draft.symbol,
		NativeDecimals: decimals,
		RPCs:           draft.rpcs,
		Explorer:       draft.explorer,
	})
	if err != nil {
		spin.Error(err.Error())
		return false, err
	}
	spin.Success(fmt.Sprintf(i18n.T("config.network.saved"), added.Slug))
	for _, warning := range added.Warnings {
		fmt.Println(theme.Warning(networkWarningText(warning)))
	}
	if err := a.reloadRegistries(); err != nil {
		return false, err
	}
	return true, nil
}

func networkWarningText(warning configsvc.Warning) string {
	switch warning.Kind {
	case configsvc.WarningRPCSkipped:
		return fmt.Sprintf(i18n.T("config.network.warn.rpc_skipped"), warning.Index, warning.Detail)
	case configsvc.WarningSourceFailed:
		return fmt.Sprintf(i18n.T("config.network.warn.source_failed"), warning.Detail)
	}
	return i18n.T("config.network.warn.no_explorer")
}

func parseNetworkInt(value, label string) (int64, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || parsed < 0 {
		return 0, fmt.Errorf("%s %s", label, i18n.T("config.network.invalid"))
	}
	return parsed, nil
}

func parseNetworkDecimals(value string) (uint8, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, fmt.Errorf("%s %s", i18n.T("config.network.decimals"), i18n.T("config.network.required"))
	}
	parsed, err := strconv.ParseUint(trimmed, 10, 8)
	if err != nil || parsed > 36 {
		return 0, fmt.Errorf("%s %s", i18n.T("config.network.decimals"), i18n.T("config.network.invalid"))
	}
	return uint8(parsed), nil
}

func printNetworkSummary(draft *networkDraft) {
	fmt.Println()
	fmt.Println(theme.Title(i18n.T("config.network.summary")))
	fmt.Println(summaryRowRequired(i18n.T("config.network.name"), draft.name))
	fmt.Println(summaryRow(i18n.T("config.network.chain_id"), draft.chainID))
	fmt.Println(summaryRowRequired(i18n.T("config.network.vm_type"), draft.vmType))
	fmt.Println(summaryRowRequired(i18n.T("config.network.symbol"), draft.symbol))
	fmt.Println(summaryRowRequired(i18n.T("config.network.decimals"), draft.decimals))
	fmt.Println(summaryRow(i18n.T("config.network.explorer"), draft.explorer))
	rpcValue := i18n.T("config.network.rpc.none")
	if len(draft.rpcs) > 0 {
		masked := make([]string, 0, len(draft.rpcs))
		for _, rpc := range draft.rpcs {
			masked = append(masked, logging.MaskRPCURL(rpc))
		}
		rpcValue = strings.Join(masked, ", ")
	}
	fmt.Println(summaryRow(i18n.T("config.network.rpc"), rpcValue))
	sourceValue := i18n.T("config.network.source.none")
	if len(draft.sources) > 0 {
		sourceValue = strings.Join(draft.sources, ", ")
	}
	fmt.Println(summaryRow(i18n.T("config.network.source"), sourceValue))
	for _, warning := range draft.warnings {
		fmt.Println(theme.Warning(networkWarningText(warning)))
	}
	fmt.Println()
}

func summaryRowRequired(label, value string) string {
	if strings.TrimSpace(value) == "" {
		return "  " + theme.Label(label+": ") + theme.Error(i18n.T("config.network.missing"))
	}
	return summaryRow(label, value)
}

func summaryRow(label, value string) string {
	shown := strings.TrimSpace(value)
	if shown == "" {
		shown = "-"
	}
	return "  " + theme.Label(label+": ") + theme.Value(shown)
}
