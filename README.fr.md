<h1 align="center">hc-deck</h1>

<p align="center">
  <b>Le confort de l'appli Herdr, dans votre terminal.</b><br>
  Toutes les sessions à gauche, celle que vous suivez en direct à droite, le tout dans herdr-core.
</p>

<p align="center"><a href="README.md">Read in English</a></p>

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/img/gruvbox-light.png">
  <img src="docs/img/gruvbox-dark.png" alt="hc-deck : la liste des sessions et leur statut à gauche, un agent au travail à droite">
</picture>

## Pourquoi

[Herdr](https://herdr.dev) garde en vie des terminaux et des agents de code en arrière-plan. Il se
compose de plusieurs programmes, et aucun ne réunissait tout :

| | Liste avec statuts en direct | Dans un terminal | Mêmes sessions que le téléphone |
|---|:---:|:---:|:---:|
| Appli Herdr (bureau) | ✓ | | ✓ |
| `herdr` (le TUI d'origine) | ✓ | ✓ | |
| `hc` (la commande de herdr-core) | | ✓ | ✓ |
| **hc-deck** | ✓ | ✓ | ✓ |

Le TUI `herdr` a son propre serveur : ce qu'on y lance n'apparaît ni dans l'appli de bureau, ni sur
le téléphone. Ces deux-là parlent à [herdr-core](https://herdr.dev/core/), et hc-deck aussi. On
lance un agent au bureau, on répond à sa question depuis le canapé, et on le reprend dans un
terminal.

## Ce qu'il fait

- **Une seule liste** : les sessions de cette machine et de celles qui y sont reliées, rangées par
  espace, avec le statut que chaque programme déclare : `working`, `blocked`, `done`, `idle`.
- **Les sessions sans espace** y sont aussi. L'appli de bureau les masque ; ici, on les voit et on
  peut les ranger.
- **Un vrai terminal à droite** : programmes plein écran, couleurs, souris, historique,
  presse-papiers. Les touches arrivent intactes au programme.
- **Regarder ne coûte rien** : suivre une session ne change rien sur vos autres écrans. Elle ne
  prend la taille du panneau que si vous y écrivez.
- **Des thèmes** : gruvbox clair et foncé, Catppuccin, Nord, Tokyo Night, ou les couleurs du
  terminal.

hc-deck ne fait rien tourner lui-même : c'est une fenêtre sur herdr-core, par son socket local.
Quittez-le, toutes les sessions continuent.

## Installation

Il faut Linux, [herdr-core](https://herdr.dev/core/) (`hc`, testé avec la 0.1.23) et Go 1.27 ou plus
récent. Non testé sur macOS.

```sh
git clone https://github.com/brvier/hc-deck.git
cd hc-deck
make install    # compile, puis copie dans ~/.local/bin
hc-deck
```

`hc-deck --list` affiche la liste en texte et s'arrête. L'interface est en anglais.

## Touches

Dans la liste :

| Touche | Action |
|---|---|
| `↑` `↓`, `j` `k`, clic | choisir la session affichée à droite |
| `Entrée`, `→`, clic à droite | écrire dans la session |
| `n` | nouvelle session : machine, dossier (`Tab` le complète, sur les autres machines aussi), commande |
| `a` | ranger dans un espace une session qui n'en a pas |
| `/` | filtrer |
| `t` | changer de thème |
| `q` | quitter, sans rien arrêter |

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/img/new-session-light.png">
  <img src="docs/img/new-session-dark.png" alt="hc-deck : le dialogue de nouvelle session, avec les dossiers qui correspondent à la saisie">
</picture>

Dans une session, tout le clavier est pour le programme, sauf :

| Touche | Action |
|---|---|
| `Ctrl+Alt+←`, `Ctrl+\`, clic à gauche | revenir à la liste |
| `Alt+↑` `Alt+↓` | session précédente ou suivante |
| `Maj+Page haut` `Maj+Page bas`, molette | relire l'historique |

Pour sélectionner du texte à la souris, gardez `Maj` enfoncée.

## Thèmes

`t` ouvre un dialogue et montre chaque thème sur tout l'écran, session comprise. Le choix est gardé dans
`~/.config/hc-deck/config.toml` :

```toml
theme = "gruvbox"
```

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/img/theme-light.png">
  <img src="docs/img/theme-dark.png" alt="hc-deck : le dialogue des thèmes, avec l'aperçu du thème choisi sur tout l'écran">
</picture>

`gruvbox` (par défaut) choisit le clair ou le foncé selon le fond du terminal. Les autres :
`gruvbox-dark`, `gruvbox-light`, `catppuccin-mocha`, `catppuccin-latte`, `nord`, `tokyo-night` et
`terminal`. Les couleurs exactes (RVB) choisies par un programme sont conservées.

## À savoir

- **Statut** : c'est le programme qui le déclare (OSC 7501). Un simple shell n'en a pas, et hc-deck
  ne devine jamais. `done` veut dire terminé, et pas encore vu.
- **Taille** : une session a une seule taille pour tous les écrans. Écrire ici la redimensionne
  aussi sur le téléphone. Si un autre écran reprend la main, hc-deck se remet à regarder.
- **Espaces** : ils appartiennent à l'appli de bureau. hc-deck les lit, et y ajoute seulement une
  session qui n'en a pas. Fermer un espace ou un onglet dans l'appli termine ses sessions.
- L'API de herdr-core n'est pas encore stable : une mise à jour de `hc` peut en demander une de
  hc-deck.

## Voir aussi

[hc-tui](https://github.com/followcat/hc-tui) et [rodeo](https://github.com/lukeed/rodeo), deux
autres interfaces de terminal pour herdr-core, en Rust et plus proches du TUI d'origine. hc-deck est
volontairement plus petit : une liste, une session.

## Licence

[MIT](LICENSE). Projet personnel, sans lien avec Herdr.
