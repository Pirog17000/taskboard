import type ru from "../ru/board";

const fr: Record<keyof typeof ru, string> = {
  "board.newTicket": "Nouveau ticket",
  "board.projectHint": "Projet à afficher sur le tableau",
  "board.allProjects": "Tous les projets",
  "board.search": "Rechercher un ticket…",
  "board.searchHint": "Recherche par numéro, titre, description, tags et champs",
  "board.filters": "Filtres",
  "board.filtersAria": "Filtres et tri",
  "board.filtersHint": "Filtres, ordre des tickets et informations affichées sur les cartes",
  "board.moreActions": "Autres actions",
  "board.bulkEdit": "Modifier plusieurs tickets…",
  "board.bulkEditHint": "Statut, priorité, tag ou champ, pour tous les tickets concernés d'un coup",
  "board.collapseEmpty": "Réduire les colonnes vides",
  "board.collapseEmptyHint": "Colonnes qui ne contiennent aucun ticket",
  "board.loading": "Chargement du tableau…",

  "board.field.tag": "Avec le tag",
  "board.field.class": "Classe",
  "board.field.stage": "Étape",
  "board.anyTag": "n'importe lequel",
  "board.anyValue": "n'importe laquelle",
  "board.chip.tag": "Tag : {value}",
  "board.chip.search": "Recherche : {value}",
  "board.chip.remove": "Retirer le filtre",

  "board.addToColumn": "Ajouter un ticket à cette colonne",
  "board.collapseColumn": "Réduire la colonne",
  "board.expandColumn": "Développer la colonne",
  "board.expandColumnNamed": "Développer la colonne « {name} »",
  "board.dropHere": "Glissez le ticket ici",
  "board.liveCount": "· en direct : {count}",

  "board.openQuestions": "Questions sans réponse : {count}",
  "board.blockedHint": "En attente de la fin de ces tickets",
  "board.blockedBy": "en attente : {keys}",
  "board.live.running": "EN COURS",
  "board.live.done": "TERMINÉ",
  "board.live.error": "ERREUR",
  "board.card.archive": "Archiver",
  "board.card.archiveHint": "Déplacer le ticket dans les archives",
  "board.card.done": "Terminé",
  "board.card.doneHint": "Passer le ticket au statut «Terminé»",
  "board.card.priorityHint": "Priorité : modifier sans ouvrir le ticket",
  "board.card.tagHint": "Ajouter ce tag aux filtres",
};

export default fr;
