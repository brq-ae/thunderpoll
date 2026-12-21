# ADR-0017: Scales and word clouds

- **Status:** accepted
- **Date:** 2026-12-21
- **Deciders:** project owner
- **Builds on:** ADR-0005 and the approved mockup

## Scale
- One type takes the place of ratings and sliders. It has 3 to 10 points, numbered from 1, and an optional label for each end.
- Results stay hidden until the host shows them, as for polls. Results can be shown live too, once 5 people have answered.
- The results show one column for each point, and the average.

## Word cloud
- Each person sends one word or a few, up to 30 characters. They can change it until the host shows the cloud.
- Spellings count together, the same way as typed quiz answers: capitals, accents and Arabic letter forms don't matter. The cloud shows the spelling most people used.
- Only the host sees the words as they arrive. They can hide any word, before or after the cloud is shown. A hidden word never reaches phones or the big screen, in any spelling.
- Showing the cloud closes entry. The big screen shows the 60 most common words.
- Words stay with the results, like other answers. The typed answers of quizzes are still deleted after 30 days.

## Not built yet
- More than one entry per person, and an automatic word filter.
