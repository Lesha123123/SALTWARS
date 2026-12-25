# Статичный фон меню SALTWARS

Восстановленная композиция утверждённого меню (референс 1920×1080, Обелиск + сингулярность, кнопки отдельным референсом). Исходные четыре картины: `cinematic-drift-heavy-v3.webp`, `cinematic-prism-heavy-v7.webp`, `cinematic-forge-heavy-v2.webp`, `cinematic-bastion-guard-v4.webp` в `web/assets/atlas`. Разметка `vortex.svg` задаёт масштаб, четыре маски, свет и пыль; названий рас, текста, кнопок и любых анимаций в ней нет. Кнопки и заголовок — настоящий HTML/CSS.

Изменения к JPEG-макету: убраны запечённые подписи и интерфейс, мягко соединены края полей из тех же утверждённых картин. Источники картин не изменены. Пересборка bake необязательна для обычной сборки игры; WebP уже готовы и входят в исходники.

В Linux с ImageMagick и Inkscape, из корня исходного дерева (без новых сетевых загрузок):
```sh
tmp=$(mktemp -d)
for name in cinematic-drift-heavy-v3 cinematic-prism-heavy-v7 cinematic-bastion-guard-v4 cinematic-forge-heavy-v2; do
  convert "web/assets/atlas/$name.webp" "$tmp/$name.png"
done
sed -E "s@../../web/assets/atlas/([^\"]*)\\.webp@$tmp/\\1.png@g" art/menu/vortex.svg >"$tmp/vortex.svg"
inkscape "$tmp/vortex.svg" --export-filename="$tmp/vortex.png" --export-width=1920
convert "$tmp/vortex.png" -alpha off -quality 88 web/assets/menu-vortex.webp
convert "$tmp/vortex.png" -alpha off -resize 1280x720 -quality 85 art/lite/menu-vortex.webp
rm -rf "$tmp"
```

Full 1920×1080, Lite 1280×720. Это единая статичная текстура, ленивый HTTP-ресурс, не четыре загружаемых Atlas-постера во время игры. Обычный старт и переключение графики используют только соответствующий baked WebP.
