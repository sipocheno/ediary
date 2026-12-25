package providers

import (
	"context"
	"fmt"
)

type placeholderProvider struct {
	desc ProviderDescriptor
}

func (p placeholderProvider) Descriptor() ProviderDescriptor {
	return p.desc
}

func (p placeholderProvider) ListProfiles(_ context.Context, _ Session, _ OnSessionUpdate) ([]ExternalProfile, error) {
	return nil, fmt.Errorf("%w: %s", ErrProviderComingSoon, p.desc.ID)
}

func (p placeholderProvider) FetchBundle(_ context.Context, _ ExternalProfile, _ FetchOptions) (SyncBundle, error) {
	return SyncBundle{}, fmt.Errorf("%w: %s", ErrProviderComingSoon, p.desc.ID)
}

func newPlaceholderProviders() []Provider {
	return []Provider{
		placeholderProvider{desc: ProviderDescriptor{
			ID:          ProviderDnevnikRU,
			Status:      StatusComingSoon,
			PortalURL:   "https://dnevnik.ru",
			SupportsCSV: true,
			Name: map[string]string{
				"ru": "Дневник.ру",
				"en": "Dnevnik.ru",
			},
			ShortName: map[string]string{
				"ru": "Дневник.ру",
				"en": "Dnevnik.ru",
			},
			Regions: map[string]string{
				"ru": "Школы по всей России",
				"en": "Schools across Russia",
			},
			Description: map[string]string{
				"ru": "Подключение к Дневник.ру запланировано на следующий этап развития.",
				"en": "Dnevnik.ru integration is planned for a future release.",
			},
			ComingSoonMsg: map[string]string{
				"ru": "Скоро — пока вы можете загрузить оценки из CSV.",
				"en": "Coming soon — for now you can import grades from CSV.",
			},
		}},
		placeholderProvider{desc: ProviderDescriptor{
			ID:          ProviderEljur,
			Status:      StatusComingSoon,
			PortalURL:   "https://eljur.ru",
			SupportsCSV: true,
			Name: map[string]string{
				"ru": "ЭлЖур",
				"en": "ElJur",
			},
			ShortName: map[string]string{
				"ru": "ЭлЖур",
				"en": "ElJur",
			},
			Regions: map[string]string{
				"ru": "Школы России и СНГ на платформе ЭлЖур",
				"en": "Schools on the ElJur platform",
			},
			Description: map[string]string{
				"ru": "Прямая интеграция с ЭлЖур в планах разработки.",
				"en": "Direct ElJur integration is on the roadmap.",
			},
			ComingSoonMsg: map[string]string{
				"ru": "Скоро — пока вы можете загрузить оценки из CSV.",
				"en": "Coming soon — for now you can import grades from CSV.",
			},
		}},
		placeholderProvider{desc: ProviderDescriptor{
			ID:          ProviderNetCity,
			Status:      StatusComingSoon,
			PortalURL:   "https://sgo.egov66.ru",
			SupportsCSV: true,
			Name: map[string]string{
				"ru": "Сетевой Город. Образование",
				"en": "NetCity Education",
			},
			ShortName: map[string]string{
				"ru": "Сетевой Город",
				"en": "NetCity",
			},
			Regions: map[string]string{
				"ru": "Региональные порталы СГО",
				"en": "Regional NetCity portals",
			},
			Description: map[string]string{
				"ru": "Интеграция с региональными порталами «Сетевой Город» запланирована.",
				"en": "Integration with regional NetCity portals is planned.",
			},
			ComingSoonMsg: map[string]string{
				"ru": "Скоро — пока вы можете загрузить оценки из CSV.",
				"en": "Coming soon — for now you can import grades from CSV.",
			},
		}},
	}
}
