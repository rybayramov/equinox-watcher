# equinox-watcher

Bakı elan saytlarından **Chevrolet Equinox 2021+** aktiv elanlarını toplayıb gündə 3 dəfə Telegram qrupuna digest göndərən GitHub Actions job-u (Go 1.24).

## Necə işləyir

1. `sources.json`-dakı hər sayt üçün axtarış səhifəsini açır (səhifələmə ilə, sorğular arasında 3 san. fasilə).
2. Elan kartlarını CSS selector-larla oxuyur və filtrləyir: başlıqda `equinox` olmalı, il ≥ `MIN_YEAR` (default 2021) olmalıdır. İli tapılmayan elanlar atılır.
3. Elanları URL üzrə dedup edir. `state/seen.json` ilə müqayisə edib yeni elanları 🆕 ilə işarələyir. Bu fayl repo-ya commit olunur və audit izi kimi qalır.
4. Telegram-a bir digest mesajı göndərir: yeni elanlar yuxarıda, sonra ilə görə sıralanır, 4096 simvol limitinə görə lazım olduqda bölünür.
5. **Health check:** sayt xəta verərsə və ya heç bir kart oxunmazsa, mesajın sonuna ⚠️ xəbərdarlıq əlavə olunur (selector köhnəlib, ya da sayt bloklayıb). Bütün mənbələr uğursuz olarsa, run qırmızı (exit 2) bitir və state yazılmır.

Cədvəl: **09:07, 14:07, 19:07 (Bakı)**. Actions → Run workflow ilə əl ilə də işə salmaq olar (`dry_run` seçimi var).

## Quraşdırma (təxminən 10 dəqiqə)

1. **Bot:** Telegram-da @BotFather → `/newbot` → token-i götürün. Botu qrupa əlavə edin.
2. **chat_id:** qrupa istənilən mesaj yazın, sonra brauzerdə `https://api.telegram.org/bot<TOKEN>/getUpdates` açın. Cavabdakı `"chat":{"id":-100...}` dəyəri sizin `chat_id`-dir. Bot cavab almırsa, BotFather-də `/setprivacy` → Disable edin.
3. **Repo:** yeni **private** repo yaradın və bu faylları push edin.
4. **Secrets:** Settings → Secrets and variables → Actions:
   - `TELEGRAM_BOT_TOKEN`
   - `TELEGRAM_CHAT_ID`
   - (istəyə görə) Variables → `MIN_YEAR`
5. **turbo.az URL-i (vacib):** turbo.az-da Marka = Chevrolet, Model = Equinox, Buraxılış ili = 2021-dən seçin, "Göstər" basın. Ünvan sətrindəki URL-i kopyalayıb `sources.json`-da `REPLACE_ME` olan yerə yazın.
6. **tap.az:** selector-lar sayt strukturuna əsasən yazılıb, amma real səhifədə yoxlanmayıb. İlk run-da ⚠️ görsəniz, brauzerdə DevTools ilə elan kartının class-larına baxıb `sources.json`-u yeniləyin.
7. Actions → `equinox-watcher` → **Run workflow** (`dry_run` = true). Log-da mesajı yoxlayın, sonra adi rejimdə işə salın.

## Yeni sayt əlavə etmək

`sources.json`-a yeni obyekt əlavə edin: `url`, `base_url`, `card`, `link`, `title`, `price`, `attrs`, `date` selector-ları. Kod dəyişikliyi lazım deyil.

## Lokal işlətmə

```bash
go mod tidy
go test ./...
go run . -dry-run
```

## Qeydlər / risklər

- Sayt HTML strukturu dəyişərsə, selector-lar köhnələcək. Health check bunu Telegram-da dərhal göstərir.
- Saytlar GitHub Actions IP-lərini (Azure) bloklaya bilər. Bu halda ⚠️ `HTTP 403` görəcəksiniz və həll self-hosted runner-dir (məs. sizin K8s-də).
- Saytların istifadə şərtlərini nəzərə alın. Yük minimaldır: gündə 3 run, hər run-da bir neçə səhifə.
- Token heç vaxt log-a yazılmır. Təhlükəsizlik siyasəti tələb edərsə, `actions/checkout` və `actions/setup-go`-nu commit SHA-ya pin edin.
- Public repo-larda 60 gün aktivlik olmadıqda scheduled workflow söndürülür. State commit-ləri repo-nu aktiv saxlayır.
