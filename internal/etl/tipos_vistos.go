package etl

import (
	"slices"

	"eprocia/internal/models"
)

// codigosVistos devolve os códigos de tipo dos documentos do item, distintos e
// em ordem alfabética, para o catálogo de tipos (Pipeline.AoVerTipos). Ficam de
// fora o PDF avulso e o nome sem o prefixo "Evento N - ". O filtro do formato
// do código (tipos.CodigoRegistravel) fica com o catálogo.
func codigosVistos(files []models.ProcessFile) []string {
	var codigos []string
	for _, f := range files {
		if f.Avulso || !eventPrefixRegex.MatchString(f.DocName) {
			continue
		}
		if tipo := tipoDocumento(f.DocName); tipo != "" {
			codigos = append(codigos, tipo)
		}
	}
	slices.Sort(codigos)
	return slices.Compact(codigos)
}
