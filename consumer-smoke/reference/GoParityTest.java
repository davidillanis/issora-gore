package com.issora.core.test;

import com.issora.core.application.model.dto.request.NotificationUsersRequestPortDTO;
import com.issora.core.application.model.dto.request.UserCreateRequestPortDTO;
import com.issora.core.application.model.dto.response.WalletResponsePortDTO;
import com.issora.core.application.model.dto.response.WalletTransactionResponsePortDTO;
import com.issora.core.infrastructure.dto.CoordinateDTO;
import com.issora.core.infrastructure.mapper.MapperObject;
import com.issora.core.infrastructure.util.ConfigUtils;
import com.issora.core.infrastructure.util.GeoUtils;
import com.issora.core.rest.mvc.IssoraMvcExceptionHandler;

import jakarta.validation.Validation;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpMethod;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.request.MockHttpServletRequestBuilder;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.RestController;

import java.math.BigDecimal;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.request;
import static org.springframework.test.web.servlet.setup.MockMvcBuilders.standaloneSetup;

class GoParityTest {
    record Input(String method, String path, String body, String mediaType) {
        Input(String method, String path, String body) {
            this(method, path, body, "application/json");
        }
    }
    record Exchange(Input input, int status, String contentType, String allow, String accept, String acceptPatch, String body) {}

    @Test
    void exportActualResponses() throws Exception {
        var mvc = standaloneSetup(new LookupExampleController(), new CatalogExampleController(),
                new MvcExceptionHandlerSmokeTest.ExampleController(), new MediaController())
                .setControllerAdvice(new IssoraMvcExceptionHandler()).build();
        var output = new ArrayList<Exchange>();
        for (var input : List.of(
                new Input("GET", "/resources/17", ""),
                new Input("GET", "/resources/absent", ""),
                new Input("GET", "/resources/invalid-fields", ""),
                new Input("GET", "/resources/unexpected", ""),
                new Input("POST", "/catalog", "{\"name\":\"bread\",\"category\":\"food\"}"),
                new Input("POST", "/catalog", "{\"name\":\" \",\"category\":\"restricted\"}"),
                new Input("GET", "/catalog?prefix=t", ""),
                new Input("GET", "/catalog?prefix=absent", ""),
                new Input("GET", "/catalog/page?page=2", ""),
                new Input("GET", "/catalog/page?sortBy=cost", ""),
                new Input("POST", "/mvc/input", "{unreadable"),
                new Input("POST", "/mvc/parameter", ""),
                new Input("GET", "/mvc/not-found", ""),
                new Input("GET", "/catalog/page", ""),
                new Input("GET", "/catalog/page?size=2&sortBy=name&direction=DESC", ""),
                new Input("GET", "/catalog/page?page=3&size=2", ""),
                new Input("PUT", "/mvc/media", ""),
                new Input("PATCH", "/mvc/media", "unsupported", "text/plain"))) {
            MockHttpServletRequestBuilder request = request(HttpMethod.valueOf(input.method()), input.path())
                    .accept("application/json");
            if (!input.body().isEmpty()) {
                request.contentType(input.mediaType()).content(input.body());
            }
            MvcResult result = mvc.perform(request).andReturn();
            if (result.getRequest().isAsyncStarted()) {
                result = mvc.perform(org.springframework.test.web.servlet.request.MockMvcRequestBuilders
                        .asyncDispatch(result)).andReturn();
            }
            var response = result.getResponse();
            output.add(new Exchange(input, response.getStatus(), response.getContentType(),
                    response.getHeader("Allow"), response.getHeader("Accept"),
                    response.getHeader("Accept-Patch"), response.getContentAsString()));
        }
        Files.writeString(Path.of(System.getProperty("issora.parity.output")), MapperObject.toJson(output));
    }

    @RestController
    static class MediaController {
        @PatchMapping(path = "/mvc/media", consumes = "application/json")
        void patch() {}
    }

    @Test
    void exchangeDTOs() throws Exception {
        Path fixtures = Path.of(System.getProperty("issora.dto.fixtures"));
        Path go = Path.of(System.getProperty("issora.dto.go"));
        Path java = Path.of(System.getProperty("issora.dto.java"));
        var types = Map.of(
                "wallet", WalletResponsePortDTO.class,
                "transaction", WalletTransactionResponsePortDTO.class,
                "recipients", NotificationUsersRequestPortDTO.class,
                "recipients-empty", NotificationUsersRequestPortDTO.class,
                "recipients-null", NotificationUsersRequestPortDTO.class);
        for (var entry : types.entrySet()) {
            String file = entry.getKey() + ".json";
            Class<?> type = entry.getValue();
            String javaJSON = MapperObject.toJson(MapperObject.fromJson(Files.readString(fixtures.resolve(file)), type));
            String fromGo = MapperObject.toJson(MapperObject.fromJson(Files.readString(go.resolve(file)), type));
            assertEquals(javaJSON, fromGo, file);
            Files.writeString(java.resolve(file), javaJSON);
        }
    }

    @Test
    void verifyDecimalScale() throws Exception {
        Path fixtures = Path.of(System.getProperty("issora.dto.fixtures"));
        for (String line : Files.readAllLines(fixtures.resolve("decimal-scale.tsv"))) {
            String[] fixture = line.split("\t");
            String input = fixture[0];
            String scale = fixture[1];
            if (scale.equals("invalid")) {
                assertThrows(NumberFormatException.class, () -> new BigDecimal(input), input);
            } else {
                assertEquals(Integer.parseInt(scale), new BigDecimal(input).scale(), input);
            }
        }
    }

    @Test
    void verifyEmailDomains() throws Exception {
        Path fixtures = Path.of(System.getProperty("issora.dto.fixtures"));
        try (var factory = Validation.buildDefaultValidatorFactory()) {
            var validator = factory.getValidator();
            for (String line : Files.readAllLines(fixtures.resolve("email-domain.tsv"))) {
                String[] fixture = line.split("\t");
                var violations = validator.validateValue(UserCreateRequestPortDTO.class, "email", fixture[0]);
                assertEquals(Boolean.parseBoolean(fixture[1]), violations.isEmpty(), fixture[0]);
            }
        }
    }

    @Test
    void verifyUtilityFixtures() {
        assertEquals("2026-12-07T21:30:45.123-05:00[America/Lima]",
                Instant.parse("2026-12-08T02:30:45.123Z").atZone(ConfigUtils.getPeruClock().getZone()).toString());
        assertEquals(111.19492664455873,
                GeoUtils.haversineKm(new CoordinateDTO(0, 0), new CoordinateDTO(0, 1)), 1e-12);
    }
}
