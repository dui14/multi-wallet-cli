package cli

import (
	"sort"
	"strconv"
	"strings"

	"multi-wallet-cli/cli/render"
	"multi-wallet-cli/infra/config"
	"multi-wallet-cli/infra/i18n"
)

const emptyCell = "-"

func networkListRows(networks map[string]config.Network) [][]string {
	rows := make([][]string, 0, len(networks))
	for slug, network := range networks {
		rows = append(rows, []string{
			firstNonEmpty(network.Name, slug),
			chainIDCell(network.ChainID),
			firstNonEmpty(network.VMType, emptyCell),
			firstNonEmpty(network.Explorer, emptyCell),
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		left, right := strings.ToLower(rows[i][0]), strings.ToLower(rows[j][0])
		if left != right {
			return left < right
		}
		return rows[i][0] < rows[j][0]
	})
	return rows
}

func tokenListRows(tokens map[string]map[string]config.Token, networks map[string]config.Network) [][]string {
	rows := make([][]string, 0)
	for slug, byKey := range tokens {
		display := slug
		if network, ok := networks[slug]; ok && network.Name != "" {
			display = network.Name
		}
		for _, token := range byKey {
			rows = append(rows, []string{token.Symbol, display, firstNonEmpty(token.Address, emptyCell)})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i][1] != rows[j][1] {
			return rows[i][1] < rows[j][1]
		}
		if rows[i][0] != rows[j][0] {
			return rows[i][0] < rows[j][0]
		}
		return rows[i][2] < rows[j][2]
	})
	return rows
}

func chainIDCell(chainID int64) string {
	if chainID == 0 {
		return emptyCell
	}
	return strconv.FormatInt(chainID, 10)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func buildListTable(headers []string, rows [][]string) render.Table {
	columns := make([]render.Column, len(headers))
	for index, header := range headers {
		columns[index] = render.Column{Header: header}
	}
	tableRows := make([]render.Row, len(rows))
	for index, cells := range rows {
		tableRows[index] = render.Row{Cells: cells}
	}
	return render.Table{Columns: columns, Rows: tableRows}
}

func networkListTable(networks map[string]config.Network) render.Table {
	headers := []string{
		i18n.T("config.list.col.name"),
		i18n.T("config.list.col.chain_id"),
		i18n.T("config.list.col.vm"),
		i18n.T("config.list.col.explorer"),
	}
	return buildListTable(headers, networkListRows(networks))
}

func tokenListTable(tokens map[string]map[string]config.Token, networks map[string]config.Network) render.Table {
	headers := []string{
		i18n.T("config.list.col.symbol"),
		i18n.T("config.list.col.network"),
		i18n.T("config.list.col.address"),
	}
	return buildListTable(headers, tokenListRows(tokens, networks))
}
