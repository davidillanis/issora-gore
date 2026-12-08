package com.issora.core.test;

import com.issora.core.infrastructure.dto.CoordinateDTO;
import com.issora.core.infrastructure.util.ConfigUtils;
import com.issora.core.infrastructure.util.GeoUtils;
import com.issora.core.infrastructure.mapper.MapperObject;
import com.issora.core.rest.mvc.IssoraMvcExceptionHandler;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpMethod;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.request.MockHttpServletRequestBuilder;

import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.request;
import static org.springframework.test.web.servlet.setup.MockMvcBuilders.standaloneSetup;

class GoParityTest {
    record Input(String method, String path, String body) {}
    record Exchange(Input input, int status, String contentType, String allow, String body) {}

    @Test
    void exportActualResponses() throws Exception {
        var mvc = standaloneSetup(new LookupExampleController(), new CatalogExampleController(),
                new MvcExceptionHandlerSmokeTest.ExampleController())
                .setControllerAdvice(new IssoraMvcExceptionHandler()).build();
        var output = new ArrayList<Exchange>();
        for (var input : List.of(
                new Input("GET", "/resources/17", ""),
                new Input("GET", "/resources/absent", ""),
                new Input("GET", "/resources/invalid-fields", ""),
                new Input("GET", "/resources/unexpected", ""),
                new Input("GET", "/legacy/resources/17", ""),
                new Input("GET", "/legacy/resources/optional", ""),
                new Input("GET", "/legacy/resources/absent", ""),
                new Input("POST", "/catalog", "{\"name\":\"bread\",\"category\":\"food\"}"),
                new Input("POST", "/catalog", "{\"name\":\" \",\"category\":\"restricted\"}"),
                new Input("GET", "/catalog?prefix=t", ""),
                new Input("GET", "/catalog?prefix=absent", ""),
                new Input("GET", "/catalog/page?page=2", ""),
                new Input("GET", "/catalog/page?sortBy=cost", ""),
                new Input("GET", "/legacy/catalog?prefix=t", ""),
                new Input("GET", "/legacy/catalog?prefix=absent", ""),
                new Input("POST", "/mvc/input", "{unreadable"),
                new Input("POST", "/mvc/parameter", ""),
                new Input("GET", "/mvc/not-found", ""))) {
            MockHttpServletRequestBuilder request = request(HttpMethod.valueOf(input.method()), input.path())
                    .accept("application/json");
            if (!input.body().isEmpty()) {
                request.contentType("application/json").content(input.body());
            }
            MvcResult result = mvc.perform(request).andReturn();
            if (result.getRequest().isAsyncStarted()) {
                result = mvc.perform(org.springframework.test.web.servlet.request.MockMvcRequestBuilders
                        .asyncDispatch(result)).andReturn();
            }
            var response = result.getResponse();
            output.add(new Exchange(input, response.getStatus(), response.getContentType(),
                    response.getHeader("Allow"), response.getContentAsString()));
        }
        Files.writeString(Path.of(System.getProperty("issora.parity.output")), MapperObject.toJson(output));
    }

    @Test
    void verifyUtilityFixtures() {
        assertEquals("2026-12-07T21:30:45.123-05:00[America/Lima]",
                Instant.parse("2026-12-08T02:30:45.123Z").atZone(ConfigUtils.getPeruClock().getZone()).toString());
        assertEquals(111.19492664455873,
                GeoUtils.haversineKm(new CoordinateDTO(0, 0), new CoordinateDTO(0, 1)), 1e-12);
    }
}
